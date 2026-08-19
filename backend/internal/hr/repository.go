// Package hr — repository слой для HR-домена.
package hr

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"bbs-aptcms/backend/internal/notification"
)

// Repository предоставляет доступ к данным HR.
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
// Должности
// ─────────────────────────────────────────────────────────────────────────

// GetOrCreatePosition находит должность по имени или создаёт новую.
// Поиск регистронезависимый: иначе «Слесарь» и «слесарь» дадут две записи,
// а uq_position_name регистрозависим и дубли не отсечёт.
func (r *Repository) GetOrCreatePosition(ctx context.Context, tx *sql.Tx, enterpriseID, name string) (*Position, error) {
	if tx == nil {
		return nil, fmt.Errorf("tx is nil")
	}

	q := `SELECT id, enterprise_id, name FROM hr.positions
	      WHERE enterprise_id = $1 AND lower(name) = lower($2) LIMIT 1`
	var p Position
	err := tx.QueryRowContext(ctx, q, enterpriseID, name).Scan(&p.ID, &p.EnterpriseID, &p.Name)
	if err == nil {
		return &p, nil
	}
	if err != sql.ErrNoRows {
		return nil, fmt.Errorf("GetOrCreatePosition find: %w", err)
	}

	p = Position{ID: uuid.New().String(), EnterpriseID: enterpriseID, Name: name}
	q = `INSERT INTO hr.positions (id, enterprise_id, name) VALUES ($1, $2, $3)`
	if _, err = tx.ExecContext(ctx, q, p.ID, p.EnterpriseID, p.Name); err != nil {
		return nil, fmt.Errorf("GetOrCreatePosition create: %w", err)
	}
	return &p, nil
}

// ListPositions возвращает справочник должностей предприятия.
// Системные роли-позиции (администратор предприятия, кадровик, руководитель
// подразделения) исключаются: это не должности, а учётные роли, и выбирать
// их для карточки сотрудника нельзя.
func (r *Repository) ListPositions(ctx context.Context, enterpriseID string) ([]PositionOption, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	q := `SELECT id, name FROM hr.positions
	      WHERE enterprise_id = $1 AND is_active = TRUE
	        AND name NOT IN ('Администратор предприятия', 'Кадровик', 'Руководитель подразделения')
	      ORDER BY name`
	rows, err := r.db.QueryContext(ctx, q, enterpriseID)
	if err != nil {
		return nil, fmt.Errorf("ListPositions: %w", err)
	}
	defer rows.Close()

	items := make([]PositionOption, 0)
	for rows.Next() {
		var it PositionOption
		if err := rows.Scan(&it.ID, &it.Name); err != nil {
			return nil, fmt.Errorf("ListPositions scan: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// PositionExists проверяет принадлежность должности предприятию.
func (r *Repository) PositionExists(ctx context.Context, enterpriseID, positionID string) (bool, error) {
	return r.exists(ctx,
		`SELECT COUNT(*) FROM hr.positions WHERE id = $1 AND enterprise_id = $2`,
		positionID, enterpriseID)
}

// ─────────────────────────────────────────────────────────────────────────
// Подразделения: чтение
// ─────────────────────────────────────────────────────────────────────────

// ListDepartments возвращает плоский список в порядке обхода дерева.
func (r *Repository) ListDepartments(ctx context.Context, enterpriseID, pathPrefix string) ([]DepartmentOption, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	args := []any{enterpriseID}
	q := `SELECT id, name, depth FROM hr.departments WHERE enterprise_id = $1`
	if pathPrefix != "" {
		args = append(args, pathPrefix+"%")
		q += ` AND materialized_path LIKE $2`
	}
	q += ` ORDER BY materialized_path`

	rows, err := r.db.QueryContext(ctx, q, args...)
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

// ListDepartmentNodes возвращает узлы со счётчиками сотрудников.
// Счётчик поддерева считается по материализованному пути одним запросом.
func (r *Repository) ListDepartmentNodes(ctx context.Context, scope Scope) ([]*DepartmentNode, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	args := []any{scope.EnterpriseID}
	where := "d.enterprise_id = $1"
	if scope.PathPrefix != "" {
		args = append(args, scope.PathPrefix+"%")
		where += " AND d.materialized_path LIKE $2"
	}

	q := `SELECT d.id, d.parent_id::text, d.name, COALESCE(d.code,''), d.dept_type::text,
	        d.depth, d.head_user_id::text, COALESCE(he.full_name,''), COALESCE(hu.email,''),
	        (SELECT COUNT(*) FROM hr.employees e
	          WHERE e.department_id = d.id AND e.status <> 'dismissed'),
	        (SELECT COUNT(*) FROM hr.employees e2
	          JOIN hr.departments d2 ON d2.id = e2.department_id
	          WHERE d2.materialized_path LIKE d.materialized_path || '%'
	            AND e2.status <> 'dismissed')
	      FROM hr.departments d
	      LEFT JOIN auth.users hu ON hu.id = d.head_user_id
	      LEFT JOIN hr.employees he ON he.id = hu.employee_id
	      WHERE ` + where + `
	      ORDER BY d.materialized_path`

	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("ListDepartmentNodes: %w", err)
	}
	defer rows.Close()

	nodes := make([]*DepartmentNode, 0)
	for rows.Next() {
		n := &DepartmentNode{Children: make([]*DepartmentNode, 0)}
		if err := rows.Scan(&n.ID, &n.ParentID, &n.Name, &n.Code, &n.DeptType,
			&n.Depth, &n.HeadUserID, &n.HeadName, &n.HeadEmail,
			&n.EmployeeCount, &n.SubtreeCount); err != nil {
			return nil, fmt.Errorf("ListDepartmentNodes scan: %w", err)
		}
		nodes = append(nodes, n)
	}
	return nodes, rows.Err()
}

// GetDepartmentMeta возвращает служебные поля узла.
func (r *Repository) GetDepartmentMeta(ctx context.Context, scope Scope, id string) (
	path string, depth int, parentID *string, name string, createdAt, updatedAt time.Time, err error) {

	if r.db == nil {
		err = fmt.Errorf("БД не инициализирована")
		return
	}

	args := []any{id, scope.EnterpriseID}
	where := "id = $1 AND enterprise_id = $2"
	if scope.PathPrefix != "" {
		args = append(args, scope.PathPrefix+"%")
		where += " AND materialized_path LIKE $3"
	}

	q := `SELECT materialized_path, depth, parent_id::text, name, created_at, updated_at
	      FROM hr.departments WHERE ` + where
	err = r.db.QueryRowContext(ctx, q, args...).Scan(
		&path, &depth, &parentID, &name, &createdAt, &updatedAt)
	if err == sql.ErrNoRows {
		err = nil
		return "", 0, nil, "", time.Time{}, time.Time{}, nil
	}
	if err != nil {
		err = fmt.Errorf("GetDepartmentMeta: %w", err)
	}
	return
}

// GetDepartmentPathNames возвращает названия узлов от корня до указанного.
func (r *Repository) GetDepartmentPathNames(ctx context.Context, materializedPath string) ([]string, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	// Путь вида /id1/id2/id3/ — разбираем на идентификаторы.
	ids := strings.Split(strings.Trim(materializedPath, "/"), "/")
	if len(ids) == 0 || ids[0] == "" {
		return []string{}, nil
	}

	q := `SELECT name FROM hr.departments
	      WHERE id = ANY($1::uuid[]) ORDER BY depth`
	rows, err := r.db.QueryContext(ctx, q, "{"+strings.Join(ids, ",")+"}")
	if err != nil {
		return nil, fmt.Errorf("GetDepartmentPathNames: %w", err)
	}
	defer rows.Close()

	names := make([]string, 0, len(ids))
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, fmt.Errorf("GetDepartmentPathNames scan: %w", err)
		}
		names = append(names, n)
	}
	return names, rows.Err()
}

// CountChildren возвращает число непосредственных потомков узла.
func (r *Repository) CountChildren(ctx context.Context, id string) (int, error) {
	return r.count(ctx, `SELECT COUNT(*) FROM hr.departments WHERE parent_id = $1`, id)
}

// CountEmployeesInDepartment возвращает число сотрудников непосредственно в узле.
func (r *Repository) CountEmployeesInDepartment(ctx context.Context, id string) (int, error) {
	return r.count(ctx, `SELECT COUNT(*) FROM hr.employees WHERE department_id = $1`, id)
}

// MaxSubtreeDepth возвращает максимальную глубину в поддереве узла.
// Нужна перед перемещением: триггер hr.compute_department_path проверяет
// лимит только для самого узла, а потомкам пути обновляет уже без проверки.
func (r *Repository) MaxSubtreeDepth(ctx context.Context, materializedPath string) (int, error) {
	return r.count(ctx,
		`SELECT COALESCE(MAX(depth),0) FROM hr.departments WHERE materialized_path LIKE $1`,
		materializedPath+"%")
}

// NameTakenAmongSiblings проверяет уникальность имени среди соседей.
// Ограничение uq_department_name_parent не срабатывает для корневых узлов:
// parent_id у них NULL, а NULL в UNIQUE считаются различными.
func (r *Repository) NameTakenAmongSiblings(ctx context.Context,
	enterpriseID string, parentID *string, name, excludeID string) (bool, error) {

	args := []any{enterpriseID, name}
	q := `SELECT COUNT(*) FROM hr.departments
	      WHERE enterprise_id = $1 AND lower(name) = lower($2)`
	if parentID == nil {
		q += ` AND parent_id IS NULL`
	} else {
		args = append(args, *parentID)
		q += ` AND parent_id = $` + strconv.Itoa(len(args)) + `::uuid`
	}
	if excludeID != "" {
		args = append(args, excludeID)
		q += ` AND id <> $` + strconv.Itoa(len(args)) + `::uuid`
	}

	n, err := r.count(ctx, q, args...)
	return n > 0, err
}

// ─────────────────────────────────────────────────────────────────────────
// Подразделения: запись
// ─────────────────────────────────────────────────────────────────────────

// CreateDepartment создаёт подразделение в транзакции.
func (r *Repository) CreateDepartment(ctx context.Context, tx *sql.Tx, d *Department) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	if d.ID == "" {
		d.ID = uuid.New().String()
	}
	q := `INSERT INTO hr.departments (id, enterprise_id, parent_id, name, code, dept_type)
		VALUES ($1, $2, $3, $4, $5, $6::hr.department_type)`
	_, err := tx.ExecContext(ctx, q, d.ID, d.EnterpriseID, d.ParentID,
		d.Name, nullIfEmpty(d.Code), d.DeptType)
	return err
}

// UpdateDepartment меняет название, тип и код узла.
func (r *Repository) UpdateDepartment(ctx context.Context, tx *sql.Tx, id, name, deptType, code string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	q := `UPDATE hr.departments
	      SET name = $2, dept_type = $3::hr.department_type, code = $4
	      WHERE id = $1`
	res, err := tx.ExecContext(ctx, q, id, name, deptType, nullIfEmpty(code))
	if err != nil {
		return fmt.Errorf("UpdateDepartment: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// MoveDepartment переносит узел под нового родителя.
// Пути и глубина потомков пересчитываются триггерами hr.compute_department_path
// и hr.update_children_paths.
func (r *Repository) MoveDepartment(ctx context.Context, tx *sql.Tx, id string, parentID *string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE hr.departments SET parent_id = $2::uuid WHERE id = $1`, id, parentID)
	if err != nil {
		return fmt.Errorf("MoveDepartment: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// DeleteDepartment удаляет узел.
func (r *Repository) DeleteDepartment(ctx context.Context, tx *sql.Tx, id string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM hr.departments WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("DeleteDepartment: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// LogDepartmentOperation пишет в hr.department_operations_log.
func (r *Repository) LogDepartmentOperation(ctx context.Context, tx *sql.Tx,
	enterpriseID, departmentID, operation, actorUserID string,
	sourceParent, targetParent *string, details string) error {

	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	q := `INSERT INTO hr.department_operations_log
		(enterprise_id, department_id, operation, actor_user_id,
		 source_parent_id, target_parent_id, details)
		VALUES ($1,$2,$3,$4,$5::uuid,$6::uuid,$7::jsonb)`
	_, err := tx.ExecContext(ctx, q, enterpriseID, departmentID, operation,
		actorUserID, sourceParent, targetParent, nullIfEmpty(details))
	if err != nil {
		return fmt.Errorf("LogDepartmentOperation: %w", err)
	}
	return nil
}

// DepartmentInScope проверяет принадлежность узла предприятию и области доступа.
func (r *Repository) DepartmentInScope(ctx context.Context, scope Scope, departmentID string) (bool, error) {
	args := []any{departmentID, scope.EnterpriseID}
	q := `SELECT COUNT(*) FROM hr.departments WHERE id = $1 AND enterprise_id = $2`
	if scope.PathPrefix != "" {
		args = append(args, scope.PathPrefix+"%")
		q += ` AND materialized_path LIKE $3`
	}
	n, err := r.count(ctx, q, args...)
	return n > 0, err
}

// GetUserDepartmentPath возвращает материализованный путь подразделения пользователя.
func (r *Repository) GetUserDepartmentPath(ctx context.Context, userID string) (string, error) {
	if r.db == nil {
		return "", fmt.Errorf("БД не инициализирована")
	}
	var path sql.NullString
	err := r.db.QueryRowContext(ctx,
		`SELECT d.materialized_path FROM auth.users u
		 JOIN hr.departments d ON d.id = u.department_id
		 WHERE u.id = $1`, userID).Scan(&path)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("GetUserDepartmentPath: %w", err)
	}
	return path.String, nil
}

// ─────────────────────────────────────────────────────────────────────────
// Сотрудники
// ─────────────────────────────────────────────────────────────────────────

func buildEmployeeFilter(scope Scope, f EmployeeFilter) (string, []any) {
	args := []any{scope.EnterpriseID}
	conds := []string{"e.enterprise_id = $1"}

	add := func(cond string, val any) {
		args = append(args, val)
		conds = append(conds, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}

	if scope.PathPrefix != "" {
		add("d.materialized_path LIKE ?", scope.PathPrefix+"%")
	}
	if f.Status != "" {
		add("e.status = ?::hr.employee_status", f.Status)
	}
	if f.DepartmentID != "" {
		add("e.department_id = ?::uuid", f.DepartmentID)
	}
	if f.PositionID != "" {
		add("e.position_id = ?::uuid", f.PositionID)
	}
	if f.Search != "" {
		add("(e.full_name ILIKE ? OR e.tab_number ILIKE ? OR e.phone ILIKE ? OR COALESCE(e.email,'') ILIKE ?)",
			"%"+f.Search+"%")
	}

	return strings.Join(conds, " AND "), args
}

// ListEmployees возвращает страницу реестра и общее число записей.
func (r *Repository) ListEmployees(ctx context.Context, scope Scope, f EmployeeFilter) ([]EmployeeListItem, int, error) {
	if r.db == nil {
		return nil, 0, fmt.Errorf("БД не инициализирована")
	}

	where, args := buildEmployeeFilter(scope, f)

	countQ := `SELECT COUNT(*) FROM hr.employees e
	           JOIN hr.departments d ON d.id = e.department_id
	           WHERE ` + where
	var total int
	if err := r.db.QueryRowContext(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("ListEmployees count: %w", err)
	}

	listArgs := append(append([]any{}, args...), f.PageSize, (f.Page-1)*f.PageSize)
	listQ := `SELECT e.id, e.full_name, e.tab_number, p.name, d.name, e.hire_date,
	            e.phone, COALESCE(e.email,''), COALESCE(e.photo_url,''), e.status::text,
	            e.archived_at, e.dismissed_at
	          FROM hr.employees e
	          JOIN hr.departments d ON d.id = e.department_id
	          JOIN hr.positions p ON p.id = e.position_id
	          WHERE ` + where + `
	          ORDER BY e.full_name
	          LIMIT $` + strconv.Itoa(len(args)+1) + ` OFFSET $` + strconv.Itoa(len(args)+2)

	rows, err := r.db.QueryContext(ctx, listQ, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("ListEmployees: %w", err)
	}
	defer rows.Close()

	items := make([]EmployeeListItem, 0)
	for rows.Next() {
		var it EmployeeListItem
		if err := rows.Scan(&it.ID, &it.FullName, &it.TabNumber, &it.Position, &it.Department,
			&it.HireDate, &it.Phone, &it.Email, &it.PhotoURL, &it.Status,
			&it.ArchivedAt, &it.DismissedAt); err != nil {
			return nil, 0, fmt.Errorf("ListEmployees scan: %w", err)
		}
		items = append(items, it)
	}
	return items, total, rows.Err()
}

// GetEmployeeStats возвращает счётчики над таблицей.
func (r *Repository) GetEmployeeStats(ctx context.Context, scope Scope) (*EmployeeStats, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	args := []any{scope.EnterpriseID}
	where := "e.enterprise_id = $1"
	if scope.PathPrefix != "" {
		args = append(args, scope.PathPrefix+"%")
		where += " AND d.materialized_path LIKE $2"
	}

	q := `SELECT COUNT(*),
	        COUNT(*) FILTER (WHERE e.status = 'active'),
	        COUNT(*) FILTER (WHERE e.status = 'archived'),
	        COUNT(*) FILTER (WHERE e.status = 'dismissed'
	                          AND e.dismissed_at >= NOW() - INTERVAL '90 days')
	      FROM hr.employees e
	      JOIN hr.departments d ON d.id = e.department_id
	      WHERE ` + where

	var s EmployeeStats
	if err := r.db.QueryRowContext(ctx, q, args...).Scan(
		&s.Total, &s.Active, &s.Archived, &s.DismissedLast90d); err != nil {
		return nil, fmt.Errorf("GetEmployeeStats: %w", err)
	}
	return &s, nil
}

// GetEmployee возвращает карточку сотрудника или nil.
func (r *Repository) GetEmployee(ctx context.Context, scope Scope, id string) (*EmployeeCard, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	args := []any{id, scope.EnterpriseID}
	where := "e.id = $1 AND e.enterprise_id = $2"
	if scope.PathPrefix != "" {
		args = append(args, scope.PathPrefix+"%")
		where += " AND d.materialized_path LIKE $3"
	}

	q := `SELECT e.id, e.full_name, e.tab_number, e.position_id, p.name,
	        e.department_id, d.name, e.hire_date, e.phone, COALESCE(e.email,''),
	        COALESCE(e.photo_url,''), COALESCE(e.job_instruction_url,''),
	        COALESCE(e.employment_contract_url,''), e.status::text,
	        COALESCE(e.status_reason,''), e.archived_at, e.dismissed_at,
	        e.created_at, e.updated_at
	      FROM hr.employees e
	      JOIN hr.departments d ON d.id = e.department_id
	      JOIN hr.positions p ON p.id = e.position_id
	      WHERE ` + where

	var c EmployeeCard
	err := r.db.QueryRowContext(ctx, q, args...).Scan(
		&c.ID, &c.FullName, &c.TabNumber, &c.PositionID, &c.Position,
		&c.DepartmentID, &c.Department, &c.HireDate, &c.Phone, &c.Email,
		&c.PhotoURL, &c.JobInstructionURL, &c.EmploymentContractURL, &c.Status,
		&c.StatusReason, &c.ArchivedAt, &c.DismissedAt, &c.CreatedAt, &c.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetEmployee: %w", err)
	}
	return &c, nil
}

// TabNumberTaken проверяет занятость табельного номера.
func (r *Repository) TabNumberTaken(ctx context.Context, enterpriseID, tabNumber string) (bool, error) {
	n, err := r.count(ctx,
		`SELECT COUNT(*) FROM hr.employees WHERE enterprise_id = $1 AND tab_number = $2`,
		enterpriseID, tabNumber)
	return n > 0, err
}

// PhoneTaken проверяет занятость телефона.
func (r *Repository) PhoneTaken(ctx context.Context, enterpriseID, phone string) (bool, error) {
	n, err := r.count(ctx,
		`SELECT COUNT(*) FROM hr.employees WHERE enterprise_id = $1 AND phone = $2`,
		enterpriseID, phone)
	return n > 0, err
}

// EmailTaken проверяет занятость email.
func (r *Repository) EmailTaken(ctx context.Context, enterpriseID, email string) (bool, error) {
	n, err := r.count(ctx,
		`SELECT COUNT(*) FROM hr.employees WHERE enterprise_id = $1 AND email = $2`,
		enterpriseID, email)
	return n > 0, err
}

// TabNumberTakenExcl — занятость табельного номера другим сотрудником
// (исключая текущую карточку при редактировании).
func (r *Repository) TabNumberTakenExcl(ctx context.Context, enterpriseID, tabNumber, excludeID string) (bool, error) {
	n, err := r.count(ctx,
		`SELECT COUNT(*) FROM hr.employees
		 WHERE enterprise_id = $1 AND tab_number = $2 AND id <> $3::uuid`,
		enterpriseID, tabNumber, excludeID)
	return n > 0, err
}

// PhoneTakenExcl — занятость телефона другим сотрудником.
func (r *Repository) PhoneTakenExcl(ctx context.Context, enterpriseID, phone, excludeID string) (bool, error) {
	n, err := r.count(ctx,
		`SELECT COUNT(*) FROM hr.employees
		 WHERE enterprise_id = $1 AND phone = $2 AND id <> $3::uuid`,
		enterpriseID, phone, excludeID)
	return n > 0, err
}

// EmailTakenExcl — занятость email другим сотрудником.
func (r *Repository) EmailTakenExcl(ctx context.Context, enterpriseID, email, excludeID string) (bool, error) {
	n, err := r.count(ctx,
		`SELECT COUNT(*) FROM hr.employees
		 WHERE enterprise_id = $1 AND email = $2 AND id <> $3::uuid`,
		enterpriseID, email, excludeID)
	return n > 0, err
}

// CreateEmployee создаёт карточку сотрудника в транзакции.
func (r *Repository) CreateEmployee(ctx context.Context, tx *sql.Tx, e *Employee) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	if e.ID == "" {
		e.ID = uuid.New().String()
	}

	q := `INSERT INTO hr.employees
		(id, enterprise_id, department_id, position_id, full_name, tab_number,
		 phone, email, hire_date, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::hr.employee_status)`
	_, err := tx.ExecContext(ctx, q,
		e.ID, e.EnterpriseID, e.DepartmentID, e.PositionID, e.FullName, e.TabNumber,
		e.Phone, nullIfEmpty(e.Email), e.HireDate, e.Status)
	return err
}

// UpdateEmployeeFields обновляет изменяемые поля карточки сотрудника
// (ФИО, табельный номер, должность, подразделение, дата приёма, телефон, email).
// Правомочность, уникальность и справочники проверяет Service до вызова.
func (r *Repository) UpdateEmployeeFields(ctx context.Context, tx *sql.Tx, id string,
	fullName, tabNumber, positionID, departmentID string, hireDate time.Time,
	phone, email string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	q := `UPDATE hr.employees
	      SET full_name = $2, tab_number = $3, position_id = $4,
	          department_id = $5, hire_date = $6, phone = $7, email = $8
	      WHERE id = $1`
	res, err := tx.ExecContext(ctx, q, id, fullName, tabNumber, positionID,
		departmentID, hireDate, phone, nullIfEmpty(email))
	if err != nil {
		return fmt.Errorf("UpdateEmployeeFields: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ListEmployeeStatusHistory возвращает историю смены статуса сотрудника
// от новых записей к старым. Если сотрудник не принадлежит предприятию —
// пустой список (без раскрытия наличия карточки).
func (r *Repository) ListEmployeeStatusHistory(ctx context.Context, scope Scope, id string) ([]EmployeeStatusHistoryItem, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	args := []any{id, scope.EnterpriseID}
	where := "e.id = $1 AND e.enterprise_id = $2"
	if scope.PathPrefix != "" {
		args = append(args, scope.PathPrefix+"%")
		where += " AND d.materialized_path LIKE $3"
	}

	q := `SELECT h.id, h.old_status::text, h.new_status::text, COALESCE(h.reason,''),
	        h.actor_user_id::text, h.changed_at
	      FROM hr.employee_status_history h
	      JOIN hr.employees e ON e.id = h.employee_id
	      JOIN hr.departments d ON d.id = e.department_id
	      WHERE ` + where + `
	      ORDER BY h.changed_at DESC, h.id DESC`

	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("ListEmployeeStatusHistory: %w", err)
	}
	defer rows.Close()

	items := make([]EmployeeStatusHistoryItem, 0)
	for rows.Next() {
		var it EmployeeStatusHistoryItem
		if err := rows.Scan(&it.ID, &it.OldStatus, &it.NewStatus, &it.Reason,
			&it.ActorUserID, &it.ChangedAt); err != nil {
			return nil, fmt.Errorf("ListEmployeeStatusHistory scan: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// SetEmployeeStatus меняет статус, согласуя даты со chk_employee_status_dates.
func (r *Repository) SetEmployeeStatus(ctx context.Context, tx *sql.Tx, id, status, reason string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}

	var q string
	switch status {
	case EmployeeStatusActive:
		q = `UPDATE hr.employees SET status = 'active', archived_at = NULL,
		       dismissed_at = NULL, status_reason = $2,
		       restored_from_archive_at = NOW() WHERE id = $1`
	case EmployeeStatusArchived:
		q = `UPDATE hr.employees SET status = 'archived', archived_at = NOW(),
		       dismissed_at = NULL, status_reason = $2 WHERE id = $1`
	case EmployeeStatusDismissed:
		q = `UPDATE hr.employees SET status = 'dismissed', dismissed_at = NOW(),
		       status_reason = $2 WHERE id = $1`
	default:
		return fmt.Errorf("неизвестный статус: %s", status)
	}

	res, err := tx.ExecContext(ctx, q, id, nullIfEmpty(reason))
	if err != nil {
		return fmt.Errorf("SetEmployeeStatus: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// AddStatusHistory фиксирует смену статуса (п. 4.2.3).
func (r *Repository) AddStatusHistory(ctx context.Context, tx *sql.Tx,
	employeeID, oldStatus, newStatus, reason, actorUserID string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	q := `INSERT INTO hr.employee_status_history
		(employee_id, old_status, new_status, reason, actor_user_id)
		VALUES ($1,$2::hr.employee_status,$3::hr.employee_status,$4,$5)`
	_, err := tx.ExecContext(ctx, q, employeeID, oldStatus, newStatus,
		nullIfEmpty(reason), actorUserID)
	if err != nil {
		return fmt.Errorf("AddStatusHistory: %w", err)
	}
	return nil
}

// ─────────────────────────────────────────────────────────────────────────
// SetEmployeeDocumentURL записывает ключ файла документа сотрудника
// (job_instruction_url / employment_contract_url) в колонку, имя которой
// возвращено employeeDocColumn. Пустой url очищает колонку (удаление).
// Колонка приходит из фиксированного переключателя kinds — не из пользовательского ввода.
func (r *Repository) SetEmployeeDocumentURL(ctx context.Context, tx *sql.Tx,
	employeeID, column, url string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	q := "UPDATE hr.employees SET " + column + " = $2 WHERE id = $1"
	res, err := tx.ExecContext(ctx, q, employeeID, nullIfEmpty(url))
	if err != nil {
		return fmt.Errorf("SetEmployeeDocumentURL: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// Вспомогательное
// ─────────────────────────────────────────────────────────────────────────

func (r *Repository) count(ctx context.Context, q string, args ...any) (int, error) {
	if r.db == nil {
		return 0, fmt.Errorf("БД не инициализирована")
	}
	var n int
	if err := r.db.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

func (r *Repository) exists(ctx context.Context, q string, args ...any) (bool, error) {
	n, err := r.count(ctx, q, args...)
	return n > 0, err
}

// ParseHireDate разбирает дату приёма в формате YYYY-MM-DD.
func ParseHireDate(s string) (time.Time, error) {
	return time.Parse("2006-01-02", s)
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// ─────────────────────────────────────────────────────────────────────────
// Документы подразделения (п. 4.2.2)
// ─────────────────────────────────────────────────────────────────────────

// ListDepartmentDocuments возвращает документы подразделения в пределах
// области видимости. Правомочность ограничивается через hr.departments:
// enterprise_id и (для руководителя подразделения) materialized_path.
func (r *Repository) ListDepartmentDocuments(ctx context.Context, scope Scope, departmentID string) ([]DepartmentDocument, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	args := []any{scope.EnterpriseID, departmentID}
	q := `SELECT dd.id::text, dd.department_id::text, dd.file_name, dd.file_size_bytes,
	             dd.mime_type, COALESCE(dd.description,''), dd.uploaded_by::text, dd.uploaded_at
	      FROM hr.department_documents dd
	      JOIN hr.departments d ON d.id = dd.department_id
	      WHERE d.enterprise_id = $1 AND dd.department_id = $2`
	if scope.PathPrefix != "" {
		args = append(args, scope.PathPrefix+"%")
		q += ` AND d.materialized_path LIKE $3`
	}
	q += ` ORDER BY dd.uploaded_at DESC`

	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("ListDepartmentDocuments: %w", err)
	}
	defer rows.Close()

	docs := make([]DepartmentDocument, 0)
	for rows.Next() {
		var d DepartmentDocument
		if err := rows.Scan(&d.ID, &d.DepartmentID, &d.FileName, &d.FileSizeBytes,
			&d.MimeType, &d.Description, &d.UploadedBy, &d.UploadedAt); err != nil {
			return nil, fmt.Errorf("ListDepartmentDocuments scan: %w", err)
		}
		docs = append(docs, d)
	}
	return docs, rows.Err()
}

// GetDepartmentDocumentByID возвращает документ по ID с проверкой области видимости.
// Возвращает (nil, nil), если документ не найден или вне области.
func (r *Repository) GetDepartmentDocumentByID(ctx context.Context, scope Scope, departmentID, docID string) (*DepartmentDocument, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	args := []any{scope.EnterpriseID, departmentID, docID}
	q := `SELECT dd.id::text, dd.department_id::text, dd.file_url, dd.file_name,
	             dd.file_size_bytes, dd.mime_type, COALESCE(dd.description,''),
	             dd.uploaded_by::text, dd.uploaded_at
	      FROM hr.department_documents dd
	      JOIN hr.departments d ON d.id = dd.department_id
	      WHERE d.enterprise_id = $1 AND dd.department_id = $2 AND dd.id = $3`
	if scope.PathPrefix != "" {
		args = append(args, scope.PathPrefix+"%")
		q += ` AND d.materialized_path LIKE $4`
	}

	var d DepartmentDocument
	if err := r.db.QueryRowContext(ctx, q, args...).Scan(
		&d.ID, &d.DepartmentID, &d.FileURL, &d.FileName, &d.FileSizeBytes,
		&d.MimeType, &d.Description, &d.UploadedBy, &d.UploadedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("GetDepartmentDocumentByID: %w", err)
	}
	return &d, nil
}

// CreateDepartmentDocument вставляет строку документа в транзакции.
func (r *Repository) CreateDepartmentDocument(ctx context.Context, tx *sql.Tx, d *DepartmentDocument) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	if d.ID == "" {
		d.ID = uuid.New().String()
	}
	q := `INSERT INTO hr.department_documents
		(id, department_id, file_url, file_name, file_size_bytes, mime_type, description, uploaded_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`
	_, err := tx.ExecContext(ctx, q, d.ID, d.DepartmentID, d.FileURL, d.FileName,
		d.FileSizeBytes, d.MimeType, nullIfEmpty(d.Description), d.UploadedBy)
	return err
}

// DeleteDepartmentDocument удаляет строку документа в транзакции.
// Правомочность проверена вызывающим до запуска транзакции.
func (r *Repository) DeleteDepartmentDocument(ctx context.Context, tx *sql.Tx, departmentID, docID string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	q := `DELETE FROM hr.department_documents WHERE department_id = $1 AND id = $2`
	_, err := tx.ExecContext(ctx, q, departmentID, docID)
	return err
}

// ─────────────────────────────────────────────────────────────────────────
// Заметки кадровика (п. 4.2.3.1)
// ─────────────────────────────────────────────────────────────────────────

// EmployeeInEnterprise проверяет, что сотрудник принадлежит предприятию.
func (r *Repository) EmployeeInEnterprise(ctx context.Context, enterpriseID, employeeID string) (bool, error) {
	return r.exists(ctx,
		`SELECT COUNT(*) FROM hr.employees WHERE id = $1 AND enterprise_id = $2::uuid`,
		employeeID, enterpriseID)
}

// noteSelect — общий выбор полей заметки с вычисляемым статусом и названиями.
// Автопереход в «Просрочена» происходит на чтение: активная заметка с
// наступившим remind_at отдаётся как overdue.
const noteSelectCols = `
	n.id::text, n.text,
	COALESCE(n.employee_id::text,''), COALESCE(e.full_name,''),
	COALESCE(n.department_id::text,''), COALESCE(d.name,''),
	n.author_user_id::text, COALESCE(ae.full_name,''),
	n.remind_at,
	CASE WHEN n.status = 'active' AND n.remind_at IS NOT NULL AND n.remind_at < NOW() THEN 'overdue' ELSE n.status::text END,
	COALESCE(n.completed_by::text,''), n.completed_at,
	n.created_at, n.updated_at`

const noteFromJoins = `
	FROM hr.notes n
	LEFT JOIN hr.employees e  ON e.id = n.employee_id
	LEFT JOIN hr.departments d ON d.id = n.department_id
	LEFT JOIN auth.users u  ON u.id = n.author_user_id
	LEFT JOIN hr.employees ae ON ae.id = u.employee_id`

func scanNoteItem(sc interface{ Scan(...any) error }) (*NoteItem, error) {
	var it NoteItem
	it.EmployeeID = new(string)
	it.DepartmentID = new(string)
	it.CompletedBy = new(string)
	err := sc.Scan(&it.ID, &it.Text,
		it.EmployeeID, &it.EmployeeName,
		it.DepartmentID, &it.DepartmentName,
		&it.AuthorUserID, &it.AuthorName,
		&it.RemindAt, &it.Status, it.CompletedBy, &it.CompletedAt,
		&it.CreatedAt, &it.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if *it.EmployeeID == "" {
		it.EmployeeID = nil
	}
	if *it.DepartmentID == "" {
		it.DepartmentID = nil
	}
	if *it.CompletedBy == "" {
		it.CompletedBy = nil
	}
	return &it, nil
}

// ListNotes возвращает заметки предприятия с учётом фильтров.
func (r *Repository) ListNotes(ctx context.Context, enterpriseID string, f NoteFilter) ([]NoteItem, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	args := []any{enterpriseID}
	conds := []string{"n.enterprise_id = $1"}

	add := func(cond string, val any) {
		args = append(args, val)
		conds = append(conds, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if f.Text != "" {
		add("n.text ILIKE ?", "%"+f.Text+"%")
	}
	if f.EmployeeID != "" {
		add("n.employee_id = ?::uuid", f.EmployeeID)
	}
	if f.DepartmentID != "" {
		add("n.department_id = ?::uuid", f.DepartmentID)
	}
	if f.AuthorID != "" {
		add("n.author_user_id = ?::uuid", f.AuthorID)
	}

	q := `SELECT ` + noteSelectCols + noteFromJoins + ` WHERE ` + strings.Join(conds, " AND ") + `
	      ORDER BY COALESCE(n.remind_at, n.created_at) DESC, n.created_at DESC`

	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("ListNotes: %w", err)
	}
	defer rows.Close()

	items := make([]NoteItem, 0)
	for rows.Next() {
		it, err := scanNoteItem(rows)
		if err != nil {
			return nil, fmt.Errorf("ListNotes scan: %w", err)
		}
		items = append(items, *it)
	}
	return items, rows.Err()
}

// GetNote возвращает одну заметку или nil, если её нет.
func (r *Repository) GetNote(ctx context.Context, enterpriseID, id string) (*NoteItem, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	q := `SELECT ` + noteSelectCols + noteFromJoins + ` WHERE n.id = $1 AND n.enterprise_id = $2`
	row := r.db.QueryRowContext(ctx, q, id, enterpriseID)
	it, err := scanNoteItem(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetNote: %w", err)
	}
	return it, nil
}

// CreateNote вставляет заметку в транзакции.
func (r *Repository) CreateNote(ctx context.Context, tx *sql.Tx, n *Note) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	if n.ID == "" {
		n.ID = uuid.New().String()
	}
	q := `INSERT INTO hr.notes
		(id, enterprise_id, author_user_id, text, employee_id, department_id, remind_at, status)
		VALUES ($1,$2,$3,$4,$5::uuid,$6::uuid,$7,$8::hr.note_status)`
	_, err := tx.ExecContext(ctx, q,
		n.ID, n.EnterpriseID, n.AuthorUserID, n.Text,
		n.EmployeeID, n.DepartmentID, n.RemindAt, n.Status)
	return err
}

// UpdateNote обновляет текст, привязки и напоминание заметки.
func (r *Repository) UpdateNote(ctx context.Context, enterpriseID, id, text string,
	empID, deptID *string, remindAt *time.Time) error {
	if r.db == nil {
		return fmt.Errorf("БД не инициализирована")
	}
	q := `UPDATE hr.notes
	      SET text = $3, employee_id = $4::uuid, department_id = $5::uuid, remind_at = $6
	      WHERE id = $1 AND enterprise_id = $2`
	res, err := r.db.ExecContext(ctx, q, id, enterpriseID, text, empID, deptID, remindAt)
	if err != nil {
		return fmt.Errorf("UpdateNote: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	// Перенос срока напоминания — удаляем прежнее уведомление, чтобы воркер
	// создал свежее на новое время (если подошло) и счётчик «колокольчика» не
	// показывал устаревшую запись.
	if _, err := notification.DeleteNoteReminders(ctx, r.db, id); err != nil {
		log.Printf("UpdateNote: очистка уведомлений по заметке %s: %v", id, err)
	}
	return nil
}

// CompleteNote отмечает заметку выполненной.
func (r *Repository) CompleteNote(ctx context.Context, enterpriseID, id, completedBy string) error {
	if r.db == nil {
		return fmt.Errorf("БД не инициализирована")
	}
	q := `UPDATE hr.notes
	      SET status = 'completed', completed_by = COALESCE(NULLIF($3,'')::uuid, author_user_id),
	          completed_at = NOW()
	      WHERE id = $1 AND enterprise_id = $2`
	res, err := r.db.ExecContext(ctx, q, id, enterpriseID, completedBy)
	if err != nil {
		return fmt.Errorf("CompleteNote: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	// Выполненная заметка больше не должна держать напоминание в центре и на
	// счётчике «колокольчика».
	if _, err := notification.DeleteNoteReminders(ctx, r.db, id); err != nil {
		log.Printf("CompleteNote: очистка уведомлений по заметке %s: %v", id, err)
	}
	return nil
}

// DeleteNote удаляет заметку. Правомочность проверил Service до вызова.
func (r *Repository) DeleteNote(ctx context.Context, enterpriseID, id string) error {
	if r.db == nil {
		return fmt.Errorf("БД не инициализирована")
	}
	q := `DELETE FROM hr.notes WHERE id = $1 AND enterprise_id = $2`
	res, err := r.db.ExecContext(ctx, q, id, enterpriseID)
	if err != nil {
		return fmt.Errorf("DeleteNote: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	// Вместе с заметкой убираем её уведомления-напоминания, иначе они
	// останутся висеть в центре уведомлений и на «колокольчике».
	if _, err := notification.DeleteNoteReminders(ctx, r.db, id); err != nil {
		log.Printf("DeleteNote: очистка уведомлений по заметке %s: %v", id, err)
	}
	return nil
}
