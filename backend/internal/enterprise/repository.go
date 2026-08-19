// Package enterprise — repository слой для домена предприятия.
package enterprise

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Repository предоставляет доступ к данным предприятия.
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

// enterpriseColumns — общий список колонок предприятия.
const enterpriseColumns = `id, name, inn, COALESCE(ogrn,''), COALESCE(legal_address,''),
	COALESCE(actual_address,''), COALESCE(industry,''), COALESCE(contact_person_name,''),
	COALESCE(contact_phone,''), COALESCE(contact_email,''), COALESCE(logo_url,''),
	COALESCE(timezone,'Europe/Moscow'), language::text, registration_date,
	trial_ends_at, subscription_ends_at, read_only_until, auto_renew, created_at, updated_at`

func scanEnterprise(row *sql.Row) (*Enterprise, error) {
	var e Enterprise
	err := row.Scan(
		&e.ID, &e.Name, &e.INN, &e.OGRN, &e.LegalAddress, &e.ActualAddress,
		&e.Industry, &e.ContactPersonName, &e.ContactPhone, &e.ContactEmail,
		&e.LogoURL, &e.Timezone, &e.Language, &e.RegistrationDate,
		&e.TrialEndsAt, &e.SubscriptionEndsAt, &e.ReadOnlyUntil,
		&e.AutoRenew, &e.CreatedAt, &e.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// GetByID возвращает предприятие по идентификатору или nil.
func (r *Repository) GetByID(ctx context.Context, id string) (*Enterprise, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	q := `SELECT ` + enterpriseColumns + ` FROM enterprise.enterprises WHERE id = $1 LIMIT 1`
	e, err := scanEnterprise(r.db.QueryRowContext(ctx, q, id))
	if err != nil {
		return nil, fmt.Errorf("GetByID: %w", err)
	}
	return e, nil
}

// GetByINN возвращает предприятие по ИНН или nil, если не найдено.
func (r *Repository) GetByINN(ctx context.Context, inn string) (*Enterprise, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	q := `SELECT ` + enterpriseColumns + ` FROM enterprise.enterprises WHERE inn = $1 LIMIT 1`
	e, err := scanEnterprise(r.db.QueryRowContext(ctx, q, inn))
	if err != nil {
		return nil, fmt.Errorf("GetByINN: %w", err)
	}
	return e, nil
}

// Create создаёт новое предприятие в транзакции.
func (r *Repository) Create(ctx context.Context, tx *sql.Tx, e *Enterprise) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	if e.ID == "" {
		e.ID = uuid.New().String()
	}

	q := `INSERT INTO enterprise.enterprises
		(id, name, inn, ogrn, legal_address, actual_address, industry,
		 contact_person_name, contact_phone, contact_email, timezone, language,
		 registration_date, auto_renew)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::enterprise.language,$13,$14)`

	_, err := tx.ExecContext(ctx, q,
		e.ID, e.Name, e.INN, e.OGRN, e.LegalAddress, e.ActualAddress,
		e.Industry, e.ContactPersonName, e.ContactPhone, e.ContactEmail,
		e.Timezone, e.Language, e.RegistrationDate, e.AutoRenew)
	return err
}

// UpdateProfile обновляет общие данные организации.
// ИНН не изменяется — он уникален и служит ключом проверки по ЕГРЮЛ.
func (r *Repository) UpdateProfile(ctx context.Context, tx *sql.Tx, id string, req ProfileUpdateRequest) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	q := `UPDATE enterprise.enterprises SET
			name = $2, ogrn = NULLIF($3,''), legal_address = NULLIF($4,''),
			actual_address = NULLIF($5,''), industry = NULLIF($6,''),
			contact_person_name = NULLIF($7,''), contact_phone = NULLIF($8,''),
			contact_email = NULLIF($9,'')
		  WHERE id = $1`
	res, err := tx.ExecContext(ctx, q, id, req.Name, req.OGRN, req.LegalAddress,
		req.ActualAddress, req.Industry, req.ContactPersonName,
		req.ContactPhone, req.ContactEmail)
	if err != nil {
		return fmt.Errorf("UpdateProfile: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// UpdateSettings обновляет часовой пояс и язык интерфейса.
func (r *Repository) UpdateSettings(ctx context.Context, tx *sql.Tx, id, timezone, language string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	q := `UPDATE enterprise.enterprises
	      SET timezone = $2, language = $3::enterprise.language
	      WHERE id = $1`
	res, err := tx.ExecContext(ctx, q, id, timezone, language)
	if err != nil {
		return fmt.Errorf("UpdateSettings: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// GetTrialTariff возвращает пробный тариф.
func (r *Repository) GetTrialTariff(ctx context.Context) (*Tariff, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	q := `SELECT id, name, max_employees, max_storage_mb, max_campaigns_per_month,
	       max_ai_generations, period_months, price_rub, is_trial, is_active, created_at
	       FROM enterprise.tariffs WHERE is_trial = true AND is_active = true LIMIT 1`

	var t Tariff
	err := r.db.QueryRowContext(ctx, q).Scan(
		&t.ID, &t.Name, &t.MaxEmployees, &t.MaxStorageMB, &t.MaxCampaignsPerMonth,
		&t.MaxAIGenerations, &t.PeriodMonths, &t.PriceRub, &t.IsTrial, &t.IsActive, &t.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetTrialTariff: %w", err)
	}
	return &t, nil
}

// StorageUsage возвращает суммарное использование хранилища предприятием (в байтах).
// Учитываются файлы из kb_documents, department_documents и billing_documents (кроме автогенерированных).
func (r *Repository) StorageUsage(ctx context.Context, tx interface {
	QueryRowContext(context.Context, string, ...interface{}) *sql.Row
}, enterpriseID string) (int64, error) {
	if tx == nil {
		return 0, fmt.Errorf("tx is nil")
	}

	query := `
		SELECT COALESCE(SUM(bytes), 0) FROM (
			SELECT COALESCE(file_size_bytes, 0) as bytes FROM content.kb_documents WHERE enterprise_id = $1
			UNION ALL
			SELECT COALESCE(dd.file_size_bytes, 0) as bytes
			       FROM hr.department_documents dd
			       JOIN hr.departments d ON d.id = dd.department_id
			       WHERE d.enterprise_id = $1
			UNION ALL
			SELECT COALESCE(file_size_bytes, 0) as bytes FROM enterprise.billing_documents WHERE enterprise_id = $1 AND is_auto_generated = FALSE
		) t
	`
	row := tx.QueryRowContext(ctx, query, enterpriseID)

	var total int64
	if err := row.Scan(&total); err != nil {
		return 0, fmt.Errorf("StorageUsage: %w", err)
	}

	return total, nil
}

// GetActiveSubscription возвращает активную подписку предприятия (с датой окончания в будущем).
// Возвращает nil, если нет активной подписки.
func (r *Repository) GetActiveSubscription(ctx context.Context, tx interface {
	QueryRowContext(context.Context, string, ...interface{}) *sql.Row
}, enterpriseID string) (*Subscription, error) {
	if tx == nil {
		return nil, fmt.Errorf("tx is nil")
	}

	q := `
		SELECT id, enterprise_id, tariff_id, started_at, ends_at, auto_renew
		FROM enterprise.subscriptions
		WHERE enterprise_id = $1 AND ends_at > NOW()
		ORDER BY ends_at DESC
		LIMIT 1
	`

	var s Subscription
	row := tx.QueryRowContext(ctx, q, enterpriseID)
	err := row.Scan(&s.ID, &s.EnterpriseID, &s.TariffID, &s.StartedAt, &s.EndsAt, &s.AutoRenew)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetActiveSubscription: %w", err)
	}

	return &s, nil
}

// GetExpiringSubscriptions возвращает подписки, срок которых истекает в течение specifiedDays дней
func (r *Repository) GetExpiringSubscriptions(ctx context.Context, specifiedDays int) ([]*Subscription, error) {
	query := `
		SELECT id, enterprise_id, tariff_id, started_at, ends_at, auto_renew
		FROM enterprise.subscriptions
		WHERE ends_at BETWEEN NOW() AND NOW() + INTERVAL '1 day' * $1
		AND tariff_id IN (
			SELECT id FROM enterprise.tariffs 
			WHERE is_trial = FALSE
		)
		ORDER BY ends_at ASC
	`

	rows, err := r.db.QueryContext(ctx, query, specifiedDays)
	if err != nil {
		return nil, fmt.Errorf("GetExpiringSubscriptions: %w", err)
	}
	defer rows.Close()

	var subscriptions []*Subscription
	for rows.Next() {
		var s Subscription
		err := rows.Scan(&s.ID, &s.EnterpriseID, &s.TariffID, &s.StartedAt, &s.EndsAt, &s.AutoRenew)
		if err != nil {
			return nil, fmt.Errorf("GetExpiringSubscriptions scan: %w", err)
		}
		subscriptions = append(subscriptions, &s)
	}

	return subscriptions, rows.Err()
}

// GetBankDetails возвращает текущие банковские реквизиты предприятия
func (r *Repository) GetBankDetails(ctx context.Context, enterpriseID string) (*BankDetails, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	q := `
		SELECT id, bank_name, bik, correspondent_account, checking_account, 
		       recipient_name, recipient_inn, recipient_kpp, is_current, created_at, updated_at
		FROM enterprise.bank_details 
		WHERE enterprise_id = $1 AND is_current = TRUE
		LIMIT 1
	`

	var bd BankDetails
	row := r.db.QueryRowContext(ctx, q, enterpriseID)
	err := row.Scan(
		&bd.ID, &bd.BankName, &bd.BIK, &bd.CorrespondentAccount, &bd.CheckingAccount,
		&bd.RecipientName, &bd.RecipientINN, &bd.RecipientKPP, &bd.IsCurrent,
		&bd.CreatedAt, &bd.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetBankDetails: %w", err)
	}

	return &bd, nil
}

// HasAutoInvoiceForPeriod проверяет, существует ли уже автосчёт для заданного предприятия и периода
func (r *Repository) HasAutoInvoiceForPeriod(ctx context.Context, enterpriseID string, periodEndsAt time.Time) (bool, error) {
	var exists bool
	query := `
		SELECT EXISTS (
			SELECT 1 FROM enterprise.billing_documents 
			WHERE enterprise_id = $1 
			AND doc_type = 'invoice' 
			AND is_auto_generated = TRUE 
			AND subscription_period_ends = $2
		)
	`

	row := r.db.QueryRowContext(ctx, query, enterpriseID, periodEndsAt)
	err := row.Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("HasAutoInvoiceForPeriod: %w", err)
	}

	return exists, nil
}

// GetTariffByID возвращает тариф по ID.
func (r *Repository) GetTariffByID(ctx context.Context, tx interface {
	QueryRowContext(context.Context, string, ...interface{}) *sql.Row
}, tariffID string) (*Tariff, error) {
	if tx == nil {
		return nil, fmt.Errorf("tx is nil")
	}

	q := `
		SELECT id, name, max_employees, max_storage_mb, max_campaigns_per_month,
		       max_ai_generations, period_months, price_rub, is_trial, is_active, created_at
		FROM enterprise.tariffs
		WHERE id = $1
		LIMIT 1
	`

	var t Tariff
	row := tx.QueryRowContext(ctx, q, tariffID)
	err := row.Scan(
		&t.ID, &t.Name, &t.MaxEmployees, &t.MaxStorageMB, &t.MaxCampaignsPerMonth,
		&t.MaxAIGenerations, &t.PeriodMonths, &t.PriceRub, &t.IsTrial, &t.IsActive, &t.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetTariffByID: %w", err)
	}

	return &t, nil
}

// GetEnterpriseTrialEndsAt возвращает дату окончания пробного периода предприятия.
func (r *Repository) GetEnterpriseTrialEndsAt(ctx context.Context, tx interface {
	QueryRowContext(context.Context, string, ...interface{}) *sql.Row
}, enterpriseID string) (*time.Time, error) {
	if tx == nil {
		return nil, fmt.Errorf("tx is nil")
	}

	var trialEndsAt *time.Time
	q := "SELECT trial_ends_at FROM enterprise.enterprises WHERE id = $1"
	row := tx.QueryRowContext(ctx, q, enterpriseID)
	err := row.Scan(&trialEndsAt)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("предприятие с ID %s не найдено", enterpriseID)
	}
	if err != nil {
		return nil, fmt.Errorf("GetEnterpriseTrialEndsAt: %w", err)
	}

	return trialEndsAt, nil
}

// CreateSubscription создаёт подписку в транзакции.
func (r *Repository) CreateSubscription(ctx context.Context, tx *sql.Tx, s *Subscription) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	if s.ID == "" {
		s.ID = uuid.New().String()
	}

	q := `INSERT INTO enterprise.subscriptions
		(id, enterprise_id, tariff_id, started_at, ends_at, auto_renew)
		VALUES ($1,$2,$3,$4,$5,$6)`
	_, err := tx.ExecContext(ctx, q, s.ID, s.EnterpriseID, s.TariffID, s.StartedAt, s.EndsAt, s.AutoRenew)
	return err
}

// ─────────────────────────────────────────────────────────────────────────
// Банковские реквизиты
// ─────────────────────────────────────────────────────────────────────────

// bankColumns — колонки реквизитов. bik и счета имеют тип CHAR, поэтому
// Postgres дополняет их пробелами справа — обязателен TRIM.
const bankColumns = `id, enterprise_id, bank_name, TRIM(bik), TRIM(correspondent_account),
	TRIM(checking_account), recipient_name, recipient_inn, COALESCE(recipient_kpp,''),
	is_current, created_at, updated_at`

// GetCurrentBankDetails возвращает действующие реквизиты предприятия или nil.
func (r *Repository) GetCurrentBankDetails(ctx context.Context, enterpriseID string) (*BankDetails, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	q := `SELECT ` + bankColumns + `
	      FROM enterprise.bank_details
	      WHERE enterprise_id = $1 AND is_current = TRUE LIMIT 1`

	var bd BankDetails
	err := r.db.QueryRowContext(ctx, q, enterpriseID).Scan(
		&bd.ID, &bd.EnterpriseID, &bd.BankName, &bd.BIK, &bd.CorrespondentAccount,
		&bd.CheckingAccount, &bd.RecipientName, &bd.RecipientINN, &bd.RecipientKPP,
		&bd.IsCurrent, &bd.CreatedAt, &bd.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetCurrentBankDetails: %w", err)
	}
	return &bd, nil
}

// CreateBankDetails создаёт банковские реквизиты в транзакции.
func (r *Repository) CreateBankDetails(ctx context.Context, tx *sql.Tx, bd *BankDetails) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	if bd.ID == "" {
		bd.ID = uuid.New().String()
	}

	q := `INSERT INTO enterprise.bank_details
		(id, enterprise_id, bank_name, bik, correspondent_account, checking_account,
		 recipient_name, recipient_inn, recipient_kpp, is_current)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING created_at, updated_at`
	return tx.QueryRowContext(ctx, q,
		bd.ID, bd.EnterpriseID, bd.BankName, bd.BIK, bd.CorrespondentAccount, bd.CheckingAccount,
		bd.RecipientName, bd.RecipientINN, NullIfEmpty(bd.RecipientKPP), bd.IsCurrent,
	).Scan(&bd.CreatedAt, &bd.UpdatedAt)
}

// UpdateBankDetails обновляет существующую запись реквизитов.
//
// Запись остаётся одна: enterprise.bank_details_history хранит историю
// на уровне отдельных полей и ссылается на bank_details_id. Создание новой
// строки на каждое изменение сломало бы эти ссылки и потребовало бы обходить
// уникальный частичный индекс idx_bank_details_current.
func (r *Repository) UpdateBankDetails(ctx context.Context, tx *sql.Tx, bd *BankDetails) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	q := `UPDATE enterprise.bank_details SET
			bank_name = $2, bik = $3, correspondent_account = $4, checking_account = $5,
			recipient_name = $6, recipient_inn = $7, recipient_kpp = $8
		  WHERE id = $1`
	_, err := tx.ExecContext(ctx, q, bd.ID, bd.BankName, bd.BIK,
		bd.CorrespondentAccount, bd.CheckingAccount, bd.RecipientName,
		bd.RecipientINN, NullIfEmpty(bd.RecipientKPP))
	if err != nil {
		return fmt.Errorf("UpdateBankDetails: %w", err)
	}
	return nil
}

// AddBankHistory добавляет запись в историю изменений реквизитов.
func (r *Repository) AddBankHistory(ctx context.Context, tx *sql.Tx,
	bankDetailsID, changedBy, field, oldValue, newValue string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	q := `INSERT INTO enterprise.bank_details_history
		(bank_details_id, changed_by, field_name, old_value, new_value)
		VALUES ($1,$2,$3,$4,$5)`
	_, err := tx.ExecContext(ctx, q, bankDetailsID, changedBy, field,
		NullIfEmpty(oldValue), NullIfEmpty(newValue))
	if err != nil {
		return fmt.Errorf("AddBankHistory: %w", err)
	}
	return nil
}

// ListBankHistory возвращает историю изменений реквизитов предприятия.
func (r *Repository) ListBankHistory(ctx context.Context, enterpriseID string) ([]BankHistoryEntry, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	q := `SELECT h.id, h.field_name, COALESCE(h.old_value,''), COALESCE(h.new_value,''),
	        COALESCE(e.full_name, u.email, 'Система'), COALESCE(u.role::text, ''), h.changed_at
	      FROM enterprise.bank_details_history h
	      JOIN enterprise.bank_details b ON b.id = h.bank_details_id
	      LEFT JOIN auth.users u ON u.id = h.changed_by
	      LEFT JOIN hr.employees e ON e.id = u.employee_id
	      WHERE b.enterprise_id = $1
	      ORDER BY h.changed_at DESC, h.id DESC`

	rows, err := r.db.QueryContext(ctx, q, enterpriseID)
	if err != nil {
		return nil, fmt.Errorf("ListBankHistory: %w", err)
	}
	defer rows.Close()

	items := make([]BankHistoryEntry, 0)
	for rows.Next() {
		var it BankHistoryEntry
		if err := rows.Scan(&it.ID, &it.Field, &it.OldValue, &it.NewValue,
			&it.User, &it.Role, &it.ChangedAt); err != nil {
			return nil, fmt.Errorf("ListBankHistory scan: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// ─────────────────────────────────────────────────────────────────────────
// Пользователи предприятия
//
// Запросы к схеме auth выполняются напрямую: пакет auth импортирует
// enterprise, и обратный импорт создал бы цикл. Обратный приём уже
// используется в auth.Repository.GetEnterpriseName.
// ─────────────────────────────────────────────────────────────────────────

// ListUsers возвращает пользователей предприятия для вкладки «Пользователи и роли».
func (r *Repository) ListUsers(ctx context.Context, enterpriseID string) ([]UserListItem, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	q := `SELECT u.id, u.email, COALESCE(e.full_name,''), u.role::text, u.status::text,
	        u.two_fa_enabled, u.department_id::text, COALESCE(d.name,''),
	        u.invited_at, u.invite_expires, u.created_at,
	        (SELECT MAX(a.created_at) FROM auth.audit_log a
	           WHERE a.actor_user_id = u.id AND a.action = 'login_success')
	      FROM auth.users u
	      LEFT JOIN hr.employees e ON e.id = u.employee_id
	      LEFT JOIN hr.departments d ON d.id = u.department_id
	      WHERE u.enterprise_id = $1 AND u.role <> 'employee'
	      ORDER BY u.created_at`

	rows, err := r.db.QueryContext(ctx, q, enterpriseID)
	if err != nil {
		return nil, fmt.Errorf("ListUsers: %w", err)
	}
	defer rows.Close()

	items := make([]UserListItem, 0)
	for rows.Next() {
		var it UserListItem
		if err := rows.Scan(&it.ID, &it.Email, &it.FullName, &it.Role, &it.Status,
			&it.TwoFaEnabled, &it.DepartmentID, &it.Department,
			&it.InvitedAt, &it.InviteExpires, &it.CreatedAt, &it.LastLogin); err != nil {
			return nil, fmt.Errorf("ListUsers scan: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// GetUserBrief возвращает роль, статус и предприятие пользователя.
func (r *Repository) GetUserBrief(ctx context.Context, userID string) (id, entID, role, status string, err error) {
	if r.db == nil {
		return "", "", "", "", fmt.Errorf("БД не инициализирована")
	}
	q := `SELECT id, enterprise_id, role::text, status::text FROM auth.users WHERE id = $1`
	err = r.db.QueryRowContext(ctx, q, userID).Scan(&id, &entID, &role, &status)
	if err == sql.ErrNoRows {
		return "", "", "", "", nil
	}
	if err != nil {
		return "", "", "", "", fmt.Errorf("GetUserBrief: %w", err)
	}
	return id, entID, role, status, nil
}

// CountActiveAdmins возвращает число активных администраторов предприятия.
// По п. 4.2.1 блокировка последнего администратора запрещена.
func (r *Repository) CountActiveAdmins(ctx context.Context, enterpriseID string) (int, error) {
	if r.db == nil {
		return 0, fmt.Errorf("БД не инициализирована")
	}
	var count int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM auth.users
		 WHERE enterprise_id = $1 AND role = 'enterprise_admin' AND status = 'active'`,
		enterpriseID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("CountActiveAdmins: %w", err)
	}
	return count, nil
}

// UpdateUserRole меняет роль пользователя и привязку к подразделению.
func (r *Repository) UpdateUserRole(ctx context.Context, tx *sql.Tx, userID, role string, departmentID *string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	q := `UPDATE auth.users SET role = $2::auth.user_role, department_id = $3::uuid WHERE id = $1`
	_, err := tx.ExecContext(ctx, q, userID, role, departmentID)
	if err != nil {
		return fmt.Errorf("UpdateUserRole: %w", err)
	}
	return nil
}

// UpdateUserStatus меняет статус пользователя (активен / заблокирован).
func (r *Repository) UpdateUserStatus(ctx context.Context, tx *sql.Tx, userID, status string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	q := `UPDATE auth.users SET status = $2::auth.user_status,
	        failed_attempts = CASE WHEN $2 = 'active' THEN 0 ELSE failed_attempts END,
	        blocked_until = CASE WHEN $2 = 'active' THEN NULL ELSE blocked_until END
	      WHERE id = $1`
	_, err := tx.ExecContext(ctx, q, userID, status)
	if err != nil {
		return fmt.Errorf("UpdateUserStatus: %w", err)
	}
	return nil
}

// ListDepartments возвращает плоский список подразделений предприятия,
// упорядоченный по материализованному пути (порядок обхода дерева).
func (r *Repository) ListDepartments(ctx context.Context, enterpriseID string) ([]DepartmentOption, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	q := `SELECT id, name, depth FROM hr.departments
	      WHERE enterprise_id = $1 ORDER BY materialized_path`

	rows, err := r.db.QueryContext(ctx, q, enterpriseID)
	if err != nil {
		return nil, fmt.Errorf("ListDepartments: %w", err)
	}
	defer rows.Close()

	items := make([]DepartmentOption, 0)
	for rows.Next() {
		var it DepartmentOption
		if err := rows.Scan(&it.ID, &it.Name, &it.Depth); err != nil {
			return nil, fmt.Errorf("ListDepartments scan: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// CreateBillingDocument создаёт новый финансовый документ в транзакции.
func (r *Repository) CreateBillingDocument(ctx context.Context, tx *sql.Tx, doc *BillingDocument) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}

	if doc.ID == "" {
		doc.ID = uuid.New().String()
	}

	q := `
		INSERT INTO enterprise.billing_documents
		(id, enterprise_id, doc_type, doc_number, issued_at, amount_rub, payment_status,
		 paid_at, file_url, file_name, file_size_bytes, comment, parent_doc_id,
		 is_auto_generated, subscription_period_ends)
		VALUES ($1, $2, $3::enterprise.doc_type, $4, $5, $6, $7::enterprise.payment_status,
		 $8, $9, $10, $11, $12, $13, $14, $15)
	`

	_, err := tx.ExecContext(ctx, q,
		doc.ID, doc.EnterpriseID, doc.DocType, doc.DocNumber, doc.IssuedAt,
		doc.AmountRub, doc.PaymentStatus, doc.PaidAt, doc.FileURL, nullIfEmptyStr(doc.FileName),
		doc.FileSizeBytes, doc.Comment, nullUUID(doc.ParentDocID),
		doc.IsAutoGenerated, doc.SubscriptionPeriodEnds)

	if err != nil {
		return fmt.Errorf("CreateBillingDocument: %w", err)
	}

	return nil
}

// GetBillingDocumentsByEnterprise возвращает список финансовых документов предприятия.
func (r *Repository) GetBillingDocumentsByEnterprise(ctx context.Context, enterpriseID string) ([]*BillingDocument, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	q := `
		SELECT id, enterprise_id, doc_type, doc_number, issued_at, amount_rub, 
		       payment_status, paid_at, file_url, file_name, file_size_bytes,
		       comment, parent_doc_id, 
		       is_auto_generated, subscription_period_ends, created_at, updated_at
		FROM enterprise.billing_documents 
		WHERE enterprise_id = $1
		ORDER BY issued_at DESC
	`

	rows, err := r.db.QueryContext(ctx, q, enterpriseID)
	if err != nil {
		return nil, fmt.Errorf("GetBillingDocumentsByEnterprise: %w", err)
	}
	defer rows.Close()

	var docs []*BillingDocument
	for rows.Next() {
		var doc BillingDocument
		var paidAt sql.NullTime
		var comment sql.NullString
		var parentDocID sql.NullString
		var fileURL sql.NullString
		var fileName sql.NullString
		var fileSizeBytes sql.NullInt64
		var subscriptionPeriodEnds sql.NullTime

		err := rows.Scan(
			&doc.ID, &doc.EnterpriseID, &doc.DocType, &doc.DocNumber,
			&doc.IssuedAt, &doc.AmountRub, &doc.PaymentStatus, &paidAt,
			&fileURL, &fileName, &fileSizeBytes, &comment, &parentDocID,
			&doc.IsAutoGenerated, &subscriptionPeriodEnds, &doc.CreatedAt, &doc.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("GetBillingDocumentsByEnterprise scan: %w", err)
		}

		if paidAt.Valid {
			doc.PaidAt = &paidAt.Time
		}
		if fileName.Valid {
			doc.FileName = fileName.String
		}
		if fileSizeBytes.Valid {
			v := fileSizeBytes.Int64
			doc.FileSizeBytes = &v
		}
		if comment.Valid {
			doc.Comment = comment.String
		}
		if parentDocID.Valid {
			doc.ParentDocID = parentDocID.String
		}
		if fileURL.Valid {
			doc.FileURL = fileURL.String
		}
		if subscriptionPeriodEnds.Valid {
			doc.SubscriptionPeriodEnds = &subscriptionPeriodEnds.Time
		}

		docs = append(docs, &doc)
	}

	return docs, rows.Err()
}

// GetBillingDocumentByID возвращает финансовый документ по ID.
func (r *Repository) GetBillingDocumentByID(ctx context.Context, docID, enterpriseID string) (*BillingDocument, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	q := `
		SELECT id, enterprise_id, doc_type, doc_number, issued_at, amount_rub, 
		       payment_status, paid_at, file_url, file_name, file_size_bytes,
		       comment, parent_doc_id, 
		       is_auto_generated, subscription_period_ends, created_at, updated_at
		FROM enterprise.billing_documents 
		WHERE id = $1 AND enterprise_id = $2
		LIMIT 1
	`

	var doc BillingDocument
	var paidAt sql.NullTime
	var comment sql.NullString
	var parentDocID sql.NullString
	var fileURL sql.NullString
	var fileName sql.NullString
	var fileSizeBytes sql.NullInt64
	var subscriptionPeriodEnds sql.NullTime

	row := r.db.QueryRowContext(ctx, q, docID, enterpriseID)
	err := row.Scan(
		&doc.ID, &doc.EnterpriseID, &doc.DocType, &doc.DocNumber,
		&doc.IssuedAt, &doc.AmountRub, &doc.PaymentStatus, &paidAt,
		&fileURL, &fileName, &fileSizeBytes, &comment, &parentDocID,
		&doc.IsAutoGenerated, &subscriptionPeriodEnds, &doc.CreatedAt, &doc.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetBillingDocumentByID: %w", err)
	}

	if paidAt.Valid {
		doc.PaidAt = &paidAt.Time
	}
	if fileName.Valid {
		doc.FileName = fileName.String
	}
	if fileSizeBytes.Valid {
		v := fileSizeBytes.Int64
		doc.FileSizeBytes = &v
	}
	if comment.Valid {
		doc.Comment = comment.String
	}
	if parentDocID.Valid {
		doc.ParentDocID = parentDocID.String
	}
	if fileURL.Valid {
		doc.FileURL = fileURL.String
	}
	if subscriptionPeriodEnds.Valid {
		doc.SubscriptionPeriodEnds = &subscriptionPeriodEnds.Time
	}

	return &doc, nil
}

// UpdateBillingDocument обновляет финансовый документ в транзакции.
func (r *Repository) UpdateBillingDocument(ctx context.Context, tx *sql.Tx, doc *BillingDocument) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}

	q := `
		UPDATE enterprise.billing_documents SET
			payment_status = $1, paid_at = $2, comment = $3, parent_doc_id = $4, updated_at = NOW()
		WHERE id = $5 AND enterprise_id = $6
	`

	var paidAt *time.Time
	if doc.PaidAt != nil {
		paidAt = doc.PaidAt
	}

	var parentDocID *string
	if doc.ParentDocID != "" {
		parentDocID = &doc.ParentDocID
	}

	res, err := tx.ExecContext(ctx, q,
		doc.PaymentStatus, paidAt, doc.Comment, parentDocID,
		doc.ID, doc.EnterpriseID,
	)
	if err != nil {
		return fmt.Errorf("UpdateBillingDocument: %w", err)
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("документ не найден или не принадлежит предприятию")
	}

	return nil
}

// UpdateBillingDocumentFile обновляет информацию о файле в транзакции.
func (r *Repository) UpdateBillingDocumentFile(ctx context.Context, tx *sql.Tx, docID, enterpriseID, fileURL string, fileSize *int64, fileName string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}

	q := `
		UPDATE enterprise.billing_documents SET
			file_url = $1, file_size_bytes = $2, file_name = $3, updated_at = NOW()
		WHERE id = $4 AND enterprise_id = $5
	`

	res, err := tx.ExecContext(ctx, q, fileURL, fileSize, fileName, docID, enterpriseID)
	if err != nil {
		return fmt.Errorf("UpdateBillingDocumentFile: %w", err)
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("документ не найден или не принадлежит предприятию")
	}

	return nil
}

// DeleteBillingDocument удаляет финансовый документ в транзакции.
func (r *Repository) DeleteBillingDocument(ctx context.Context, tx *sql.Tx, docID, enterpriseID string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}

	q := "DELETE FROM enterprise.billing_documents WHERE id = $1 AND enterprise_id = $2"

	res, err := tx.ExecContext(ctx, q, docID, enterpriseID)
	if err != nil {
		return fmt.Errorf("DeleteBillingDocument: %w", err)
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("документ не найден или не принадлежит предприятию")
	}

	return nil
}

// NullIfEmpty превращает пустую строку в NULL для nullable-колонок.
func NullIfEmpty(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

// LogAction пишет запись в auth.audit_log для действий с биллинговыми документами.
func (r *Repository) LogAction(ctx context.Context, tx *sql.Tx, enterpriseID, operatorID, action,
	entityType, entityID, _ string, details map[string]interface{}, ip, ua string) error {

	payload, _ := json.Marshal(details)

	q := `INSERT INTO auth.audit_log
		(enterprise_id, actor_user_id, actor_role, action, entity_type, entity_id, details, ip_address, user_agent)
		VALUES ($1, $2, NULL, $3, $4, $5, $6::jsonb, $7, $8)`

	args := []interface{}{
		nullUUID(enterpriseID), nullUUID(operatorID), action,
		nullIfEmptyStr(entityType), nullUUID(entityID), payload,
		nullIfEmptyStr(ip), nullIfEmptyStr(ua),
	}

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

func nullUUID(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

func nullIfEmptyStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
