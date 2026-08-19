package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Repository предоставляет доступ к данным администрирования платформы.
type Repository struct {
	db *sql.DB
}

// NewRepository создаёт Repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// BeginTx начинает транзакцию.
func (r *Repository) BeginTx(ctx context.Context) (*sql.Tx, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	return r.db.BeginTx(ctx, nil)
}

// ─────────────────────────────────────────────────────────────────────────
// Операторы
// ─────────────────────────────────────────────────────────────────────────

// CountOperators возвращает число заведённых операторов.
func (r *Repository) CountOperators(ctx context.Context) (int, error) {
	if r.db == nil {
		return 0, fmt.Errorf("БД не инициализирована")
	}
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM platform.operators`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("CountOperators: %w", err)
	}
	return n, nil
}

// CreateOperator создаёт оператора.
func (r *Repository) CreateOperator(ctx context.Context, tx *sql.Tx, o *Operator) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	if o.ID == "" {
		o.ID = uuid.New().String()
	}
	q := `INSERT INTO platform.operators (id, email, password_hash, full_name, role)
	      VALUES ($1,$2,$3,$4,$5::platform.operator_role)`
	_, err := tx.ExecContext(ctx, q, o.ID, o.Email, o.PasswordHash,
		nullIfEmpty(o.FullName), o.Role)
	return err
}

// GetOperatorByEmail возвращает оператора или nil.
func (r *Repository) GetOperatorByEmail(ctx context.Context, email string) (*Operator, error) {
	return r.getOperator(ctx, `email = $1`, email)
}

// GetOperatorByID возвращает оператора или nil.
func (r *Repository) GetOperatorByID(ctx context.Context, id string) (*Operator, error) {
	return r.getOperator(ctx, `id = $1`, id)
}

func (r *Repository) getOperator(ctx context.Context, where string, arg any) (*Operator, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	q := `SELECT id, email, password_hash, COALESCE(full_name,''), role::text,
	        is_active, must_change_password, failed_attempts, blocked_until,
	        last_login_at, created_at
	      FROM platform.operators WHERE ` + where + ` LIMIT 1`

	var o Operator
	err := r.db.QueryRowContext(ctx, q, arg).Scan(
		&o.ID, &o.Email, &o.PasswordHash, &o.FullName, &o.Role,
		&o.IsActive, &o.MustChangePassword, &o.FailedAttempts, &o.BlockedUntil,
		&o.LastLoginAt, &o.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("getOperator: %w", err)
	}
	return &o, nil
}

// TouchLogin отмечает успешный вход.
func (r *Repository) TouchLogin(ctx context.Context, id string) error {
	if r.db == nil {
		return fmt.Errorf("БД не инициализирована")
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE platform.operators SET last_login_at = NOW(), failed_attempts = 0 WHERE id = $1`, id)
	return err
}

// LogAction пишет в platform.audit_log.
func (r *Repository) LogAction(ctx context.Context, tx *sql.Tx, operatorID, action,
	entityType, entityID, enterpriseID string, details map[string]any, ip, ua string) error {

	payload, _ := json.Marshal(details)

	q := `INSERT INTO platform.audit_log
		(operator_id, action, entity_type, entity_id, enterprise_id, details, ip_address, user_agent)
		VALUES ($1::uuid,$2,$3,$4::uuid,$5::uuid,$6::jsonb,$7,$8)`
	args := []any{nullIfEmpty(operatorID), action, nullIfEmpty(entityType),
		nullIfEmpty(entityID), nullIfEmpty(enterpriseID), payload,
		nullIfEmpty(ip), nullIfEmpty(ua)}

	var err error
	if tx != nil {
		_, err = tx.ExecContext(ctx, q, args...)
	} else {
		_, err = r.db.ExecContext(ctx, q, args...)
	}
	if err != nil {
		return fmt.Errorf("LogAction: %w", err)
	}
	return nil
}

// ─────────────────────────────────────────────────────────────────────────
// Предприятия
// ─────────────────────────────────────────────────────────────────────────

// ListEnterprises возвращает реестр предприятий со счётчиками.
func (r *Repository) ListEnterprises(ctx context.Context, search string) ([]EnterpriseListItem, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	q := `SELECT e.id, e.name, e.inn, COALESCE(e.contact_email,''),
	        e.registration_date, e.trial_ends_at,
	        (SELECT COUNT(*) FROM auth.users u WHERE u.enterprise_id = e.id),
	        (SELECT COUNT(*) FROM hr.employees em WHERE em.enterprise_id = e.id),
	        (SELECT COUNT(*) FROM hr.departments d WHERE d.enterprise_id = e.id)
	      FROM enterprise.enterprises e
	      WHERE ($1 = '' OR e.name ILIKE '%' || $1 || '%' OR e.inn ILIKE '%' || $1 || '%')
	      ORDER BY e.registration_date DESC`

	rows, err := r.db.QueryContext(ctx, q, search)
	if err != nil {
		return nil, fmt.Errorf("ListEnterprises: %w", err)
	}
	defer rows.Close()

	items := make([]EnterpriseListItem, 0)
	for rows.Next() {
		var it EnterpriseListItem
		if err := rows.Scan(&it.ID, &it.Name, &it.INN, &it.ContactEmail,
			&it.RegistrationDate, &it.TrialEndsAt,
			&it.UserCount, &it.EmployeeCount, &it.DepartmentCount); err != nil {
			return nil, fmt.Errorf("ListEnterprises scan: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// GetEnterprise возвращает сведения о предприятии или nil.
func (r *Repository) GetEnterprise(ctx context.Context, id string) (*EnterpriseDetails, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	q := `SELECT e.id, e.name, e.inn, COALESCE(e.ogrn,''), COALESCE(e.legal_address,''),
	        COALESCE(e.actual_address,''), COALESCE(e.industry,''), COALESCE(e.contact_person_name,''),
	        COALESCE(e.contact_phone,''), COALESCE(e.contact_email,''), COALESCE(e.logo_url,''),
	        COALESCE(e.timezone,''), e.language::text,
	        e.registration_date, e.trial_ends_at,
	        COALESCE((SELECT t.name FROM enterprise.subscriptions s
	                   JOIN enterprise.tariffs t ON t.id = s.tariff_id
	                   WHERE s.enterprise_id = e.id
	                   ORDER BY s.ends_at DESC LIMIT 1), ''),
	        (SELECT COUNT(*) FROM auth.users u WHERE u.enterprise_id = e.id),
	        (SELECT COUNT(*) FROM hr.employees em WHERE em.enterprise_id = e.id),
	        (SELECT COUNT(*) FROM hr.departments d WHERE d.enterprise_id = e.id)
	      FROM enterprise.enterprises e WHERE e.id = $1`

	var d EnterpriseDetails
	err := r.db.QueryRowContext(ctx, q, id).Scan(
		&d.ID, &d.Name, &d.INN, &d.OGRN, &d.LegalAddress, &d.ActualAddress, &d.Industry,
		&d.ContactPersonName, &d.ContactPhone, &d.ContactEmail, &d.LogoURL,
		&d.Timezone, &d.Language, &d.RegistrationDate, &d.TrialEndsAt,
		&d.TariffName, &d.UserCount, &d.EmployeeCount, &d.DepartmentCount)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetEnterprise: %w", err)
	}
	return &d, nil
}

// UpdateEnterprise правит основные сведения.
func (r *Repository) UpdateEnterprise(ctx context.Context, tx *sql.Tx, id string, req EnterpriseUpdateRequest) error {
	q := `UPDATE enterprise.enterprises SET
	        name = $2, ogrn = NULLIF($3,''), legal_address = NULLIF($4,''),
	        industry = NULLIF($5,''), contact_person_name = NULLIF($6,''),
	        contact_phone = NULLIF($7,''), contact_email = NULLIF($8,'')
	      WHERE id = $1`
	res, err := tx.ExecContext(ctx, q, id, req.Name, req.OGRN, req.LegalAddress,
		req.Industry, req.ContactPersonName, req.ContactPhone, req.ContactEmail)
	if err != nil {
		return fmt.Errorf("UpdateEnterprise: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// PurgeEnterprise удаляет предприятие и все его следы.
//
// ВНИМАНИЕ: операция необратима — режим разработки. Порядок удаления
// продиктован внешними ключами; между auth.users, hr.departments и
// hr.employees ссылки взаимные, поэтому сначала они обнуляются.
func (r *Repository) PurgeEnterprise(ctx context.Context, tx *sql.Tx, id string) (map[string]int64, error) {
	report := map[string]int64{}

	exec := func(label, q string, args ...any) error {
		res, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return fmt.Errorf("%s: %w", label, err)
		}
		n, _ := res.RowsAffected()
		if n > 0 {
			report[label] += n
		}
		return nil
	}

	steps := []struct {
		label string
		query string
	}{
		// 1. Разрываем взаимные ссылки.
		{"departments.head_user_id",
			`UPDATE hr.departments SET head_user_id = NULL WHERE enterprise_id = $1`},
		{"users.links",
			`UPDATE auth.users SET department_id = NULL, employee_id = NULL WHERE enterprise_id = $1`},

		// 2. Зависимости сотрудников.
		{"employee_status_history",
			`DELETE FROM hr.employee_status_history WHERE employee_id IN
			   (SELECT id FROM hr.employees WHERE enterprise_id = $1)`},
		{"notes", `DELETE FROM hr.notes WHERE enterprise_id = $1`},

		// 3. Зависимости подразделений.
		{"department_documents",
			`DELETE FROM hr.department_documents WHERE department_id IN
			   (SELECT id FROM hr.departments WHERE enterprise_id = $1)`},
		{"department_operations_log",
			`DELETE FROM hr.department_operations_log WHERE enterprise_id = $1`},

		// 3.1. Уведомления: department_id ссылается на hr.departments,
		// поэтому чистим до удаления подразделений (SQLSTATE 23503).
		{"notifications",
			`DELETE FROM analytics.notifications WHERE enterprise_id = $1`},

		// 4. Персонал и оргструктура.
		{"employees", `DELETE FROM hr.employees WHERE enterprise_id = $1`},
		{"positions", `DELETE FROM hr.positions WHERE enterprise_id = $1`},
		{"departments", `DELETE FROM hr.departments WHERE enterprise_id = $1`},

		// 5. Биллинг.
		{"bank_details_history",
			`DELETE FROM enterprise.bank_details_history WHERE bank_details_id IN
			   (SELECT id FROM enterprise.bank_details WHERE enterprise_id = $1)`},
		{"bank_details", `DELETE FROM enterprise.bank_details WHERE enterprise_id = $1`},
		{"billing_documents", `DELETE FROM enterprise.billing_documents WHERE enterprise_id = $1`},
		{"subscriptions", `DELETE FROM enterprise.subscriptions WHERE enterprise_id = $1`},

		// 6. Аутентификация и журнал арендатора.
		{"otp_codes", `DELETE FROM auth.otp_codes WHERE enterprise_id = $1`},
		{"audit_log", `DELETE FROM auth.audit_log WHERE enterprise_id = $1`},
		{"users", `DELETE FROM auth.users WHERE enterprise_id = $1`},

		// 7. Само предприятие.
		{"enterprise", `DELETE FROM enterprise.enterprises WHERE id = $1`},
	}

	for _, s := range steps {
		if err := exec(s.label, s.query, id); err != nil {
			return nil, err
		}
	}

	if report["enterprise"] == 0 {
		return nil, sql.ErrNoRows
	}
	return report, nil
}

// ─────────────────────────────────────────────────────────────────────────
// Сотрудники предприятия
// ─────────────────────────────────────────────────────────────────────────

// ListEmployees возвращает сотрудников предприятия с их учётными записями.
func (r *Repository) ListEmployees(ctx context.Context, enterpriseID string) ([]EmployeeItem, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	q := `SELECT e.id, e.full_name, e.tab_number, e.phone, COALESCE(e.email,''),
	        p.name, e.position_id, d.name, e.department_id, e.hire_date, e.status::text,
	        COALESCE(u.id::text,''), COALESCE(u.email,''), COALESCE(u.role::text,'')
	      FROM hr.employees e
	      JOIN hr.positions p ON p.id = e.position_id
	      JOIN hr.departments d ON d.id = e.department_id
	      LEFT JOIN auth.users u ON u.employee_id = e.id
	      WHERE e.enterprise_id = $1
	      ORDER BY e.full_name`

	rows, err := r.db.QueryContext(ctx, q, enterpriseID)
	if err != nil {
		return nil, fmt.Errorf("ListEmployees: %w", err)
	}
	defer rows.Close()

	items := make([]EmployeeItem, 0)
	for rows.Next() {
		var it EmployeeItem
		if err := rows.Scan(&it.ID, &it.FullName, &it.TabNumber, &it.Phone, &it.Email,
			&it.Position, &it.PositionID, &it.Department, &it.DepartmentID,
			&it.HireDate, &it.Status,
			&it.AccountID, &it.AccountEmail, &it.AccountRole); err != nil {
			return nil, fmt.Errorf("ListEmployees scan: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// ListUsers возвращает учётные записи предприятия для вкладки «Пользователи».
func (r *Repository) ListUsers(ctx context.Context, enterpriseID string) ([]UserItem, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	q := `SELECT u.id, u.email, COALESCE(e.full_name, ''), u.role::text, u.status::text,
	       u.two_fa_enabled, COALESCE(d.name, ''), COALESCE(e.id::text, ''),
	       u.invited_at, u.invite_expires, u.created_at
	       FROM auth.users u
	       LEFT JOIN hr.employees e ON e.id = u.employee_id
	       LEFT JOIN hr.departments d ON d.id = u.department_id
	       WHERE u.enterprise_id = $1
	       ORDER BY u.created_at`

	rows, err := r.db.QueryContext(ctx, q, enterpriseID)
	if err != nil {
		return nil, fmt.Errorf("ListUsers: %w", err)
	}
	defer rows.Close()

	items := make([]UserItem, 0)
	for rows.Next() {
		var it UserItem
		if err := rows.Scan(&it.ID, &it.Email, &it.FullName, &it.Role, &it.Status,
			&it.TwoFAEnabled, &it.Department, &it.EmployeeID,
			&it.InvitedAt, &it.InviteExpires, &it.CreatedAt); err != nil {
			return nil, fmt.Errorf("ListUsers scan: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// GetEmployeeEnterprise возвращает предприятие сотрудника или пустую строку.
func (r *Repository) GetEmployeeEnterprise(ctx context.Context, employeeID string) (string, error) {
	if r.db == nil {
		return "", fmt.Errorf("БД не инициализирована")
	}
	var entID string
	err := r.db.QueryRowContext(ctx,
		`SELECT enterprise_id FROM hr.employees WHERE id = $1`, employeeID).Scan(&entID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("GetEmployeeEnterprise: %w", err)
	}
	return entID, nil
}

// UpdateEmployee правит карточку сотрудника.
func (r *Repository) UpdateEmployee(ctx context.Context, tx *sql.Tx, id string,
	req EmployeeUpdateRequest, positionID string, hireDate time.Time) error {

	q := `UPDATE hr.employees SET
	        full_name = $2, tab_number = $3, phone = $4, email = NULLIF($5,''),
	        position_id = $6::uuid, department_id = $7::uuid, hire_date = $8
	      WHERE id = $1`
	res, err := tx.ExecContext(ctx, q, id, req.FullName, req.TabNumber, req.Phone,
		req.Email, positionID, req.DepartmentID, hireDate)
	if err != nil {
		return fmt.Errorf("UpdateEmployee: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// PurgeEmployee удаляет сотрудника и все его следы.
// Учётная запись, связанная с карточкой, не удаляется — у неё своя жизнь;
// разрывается только ссылка employee_id.
func (r *Repository) PurgeEmployee(ctx context.Context, tx *sql.Tx, id string) (map[string]int64, error) {
	report := map[string]int64{}

	steps := []struct {
		label string
		query string
	}{
		{"users.employee_id", `UPDATE auth.users SET employee_id = NULL WHERE employee_id = $1`},
		{"employee_status_history", `DELETE FROM hr.employee_status_history WHERE employee_id = $1`},
		{"notes", `DELETE FROM hr.notes WHERE employee_id = $1`},
		{"employee", `DELETE FROM hr.employees WHERE id = $1`},
	}

	for _, s := range steps {
		res, err := tx.ExecContext(ctx, s.query, id)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.label, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			report[s.label] += n
		}
	}

	if report["employee"] == 0 {
		return nil, sql.ErrNoRows
	}
	return report, nil
}

// GetOrCreatePosition находит должность по имени или создаёт новую.
func (r *Repository) GetOrCreatePosition(ctx context.Context, tx *sql.Tx, enterpriseID, name string) (string, error) {
	var id string
	err := tx.QueryRowContext(ctx,
		`SELECT id FROM hr.positions WHERE enterprise_id = $1 AND lower(name) = lower($2) LIMIT 1`,
		enterpriseID, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != sql.ErrNoRows {
		return "", fmt.Errorf("GetOrCreatePosition find: %w", err)
	}

	id = uuid.New().String()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO hr.positions (id, enterprise_id, name) VALUES ($1,$2,$3)`,
		id, enterpriseID, name); err != nil {
		return "", fmt.Errorf("GetOrCreatePosition create: %w", err)
	}
	return id, nil
}

// SetUserPassword меняет пароль учётной записи предприятия.
func (r *Repository) SetUserPassword(ctx context.Context, tx *sql.Tx, userID, hash string) error {
	q := `UPDATE auth.users SET password_hash = $2, failed_attempts = 0,
	        blocked_until = NULL WHERE id = $1`
	res, err := tx.ExecContext(ctx, q, userID, hash)
	if err != nil {
		return fmt.Errorf("SetUserPassword: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// GetUserEnterprise возвращает предприятие учётной записи.
func (r *Repository) GetUserEnterprise(ctx context.Context, userID string) (string, error) {
	if r.db == nil {
		return "", fmt.Errorf("БД не инициализирована")
	}
	var entID string
	err := r.db.QueryRowContext(ctx,
		`SELECT enterprise_id FROM auth.users WHERE id = $1`, userID).Scan(&entID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("GetUserEnterprise: %w", err)
	}
	return entID, nil
}

// PurgeUser удаляет учётную запись и все её следы.
// Жёсткий FK на auth.users есть только у hr.departments.head_user_id —
// обнуляем его. auth.login_codes и auth.email_tokens удаляются каскадно
// (ON DELETE CASCADE), auth.otp_codes чистим явно (FK на пустоте нет).
// Записи журналов с actor_user_id сохраняются — это его история.
func (r *Repository) PurgeUser(ctx context.Context, tx *sql.Tx, userID string) error {
	if _, err := tx.ExecContext(ctx,
		`UPDATE hr.departments SET head_user_id = NULL WHERE head_user_id = $1`, userID); err != nil {
		return fmt.Errorf("PurgeUser head_user_id: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM auth.otp_codes WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("PurgeUser otp_codes: %w", err)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM auth.users WHERE id = $1`, userID)
	if err != nil {
		return fmt.Errorf("PurgeUser users: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ListDepartmentOptions возвращает подразделения предприятия для формы.
func (r *Repository) ListDepartmentOptions(ctx context.Context, enterpriseID string) ([]map[string]any, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, name, depth FROM hr.departments WHERE enterprise_id = $1 ORDER BY materialized_path`,
		enterpriseID)
	if err != nil {
		return nil, fmt.Errorf("ListDepartmentOptions: %w", err)
	}
	defer rows.Close()

	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, name string
		var depth int
		if err := rows.Scan(&id, &name, &depth); err != nil {
			return nil, err
		}
		items = append(items, map[string]any{"id": id, "name": name, "depth": depth})
	}
	return items, rows.Err()
}

// ListEnterpriseFiles возвращает список ключей файлов предприятия для удаления.
func (r *Repository) ListEnterpriseFiles(ctx context.Context, enterpriseID string) ([]string, error) {
	if r.db == nil {
		return nil, fmt.Errorf("ListEnterpriseFiles: БД не инициализирована")
	}

	files := make([]string, 0)

	// Логотип предприятия
	var logoURL string
	err := r.db.QueryRowContext(ctx,
		`SELECT COALESCE(logo_url,'') FROM enterprise.enterprises WHERE id = $1`,
		enterpriseID).Scan(&logoURL)
	if err != nil {
		return nil, fmt.Errorf("ListEnterpriseFiles logo: %w", err)
	}
	if logoURL != "" {
		files = append(files, logoURL)
	}

	// Файлы биллинговых документов
	rows, err := r.db.QueryContext(ctx,
		`SELECT file_url FROM enterprise.billing_documents WHERE enterprise_id = $1 AND file_url <> ''`,
		enterpriseID)
	if err != nil {
		return nil, fmt.Errorf("ListEnterpriseFiles billing: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var url string
		if err := rows.Scan(&url); err != nil {
			return nil, err
		}
		if url != "" {
			files = append(files, url)
		}
	}

	// Документы подразделений (через связь с departments)
	rows2, err := r.db.QueryContext(ctx,
		`SELECT dd.file_url FROM hr.department_documents dd
		 JOIN hr.departments d ON d.id = dd.department_id
		 WHERE d.enterprise_id = $1 AND dd.file_url <> ''`,
		enterpriseID)
	if err != nil {
		return nil, fmt.Errorf("ListEnterpriseFiles dept_docs: %w", err)
	}
	defer rows2.Close()
	for rows2.Next() {
		var url string
		if err := rows2.Scan(&url); err != nil {
			return nil, err
		}
		if url != "" {
			files = append(files, url)
		}
	}

	// Документы KB
	rows3, err := r.db.QueryContext(ctx,
		`SELECT file_url FROM content.kb_documents WHERE enterprise_id = $1 AND file_url <> ''`,
		enterpriseID)
	if err != nil {
		return nil, fmt.Errorf("ListEnterpriseFiles kb: %w", err)
	}
	defer rows3.Close()
	for rows3.Next() {
		var url string
		if err := rows3.Scan(&url); err != nil {
			return nil, err
		}
		if url != "" {
			files = append(files, url)
		}
	}

	return files, nil
}

// ─────────────────────────────────────────────────────────────────────────
// Обогащение ссылок журнала (вычисление данных по ID)
// ─────────────────────────────────────────────────────────────────────────

// validUUIDs оставляет только корректные UUID из набора id.
func validUUIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, err := uuid.Parse(id); err != nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// ResolveLogUsers возвращает email/роль учётных записей (auth.users)
// для набора user_id из журнала. Не найденные id отсутствуют в результате.
func (r *Repository) ResolveLogUsers(ctx context.Context, ids []string) (map[string]map[string]string, error) {
	res := make(map[string]map[string]string)
	idList := validUUIDs(ids)
	if r.db == nil || len(idList) == 0 {
		return res, nil
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT id::text, email, role::text, status::text FROM auth.users WHERE id = ANY($1::uuid[])`,
		"{"+strings.Join(idList, ",")+"}")
	if err != nil {
		return nil, fmt.Errorf("ResolveLogUsers: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, email, role, status string
		if err := rows.Scan(&id, &email, &role, &status); err != nil {
			return nil, fmt.Errorf("ResolveLogUsers scan: %w", err)
		}
		res[id] = map[string]string{"email": email, "role": role, "status": status}
	}
	return res, rows.Err()
}

// ResolveLogEnterprises возвращает названия предприятий (enterprise.enterprises)
// для набора enterprise_id из журнала.
func (r *Repository) ResolveLogEnterprises(ctx context.Context, ids []string) (map[string]string, error) {
	res := make(map[string]string)
	idList := validUUIDs(ids)
	if r.db == nil || len(idList) == 0 {
		return res, nil
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT id::text, name FROM enterprise.enterprises WHERE id = ANY($1::uuid[])`,
		"{"+strings.Join(idList, ",")+"}")
	if err != nil {
		return nil, fmt.Errorf("ResolveLogEnterprises: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("ResolveLogEnterprises scan: %w", err)
		}
		res[id] = name
	}
	return res, rows.Err()
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
