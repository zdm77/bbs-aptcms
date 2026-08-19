package auth

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Repository предоставляет доступ к данным аутентификации.
type Repository struct {
	db *sql.DB
}

// NewRepository создаёт Repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// Pool возвращает текущий пул БД (nil, если недоступно).
func (r *Repository) Pool() *sql.DB {
	return r.db
}

// userSelectColumns — общий список колонок для чтения учётной записи.
// department_id и employee_id читаются без COALESCE: они nullable и должны
// оставаться nil, а не превращаться в указатель на пустую строку.
const userSelectColumns = `id, enterprise_id, email, COALESCE(password_hash,''), role::text, status::text,
	two_fa_enabled, COALESCE(two_fa_channel, ''), email_confirmed, email_verified_at,
	department_id::text, employee_id::text,
	invited_at, invite_expires, blocked_until, failed_attempts, created_at, updated_at`

// scanUser разбирает одну строку выборки пользователя.
func scanUser(row *sql.Row) (*User, error) {
	var u User
	var deptID, empID *string
	var verifiedAt sql.NullTime
	err := row.Scan(
		&u.ID, &u.EnterpriseID, &u.Email, &u.PasswordHash,
		&u.Role, &u.Status, &u.TwoFAEnabled, &u.TwoFAChannel,
		&u.EmailConfirmed, &verifiedAt,
		&deptID, &empID,
		&u.InvitedAt, &u.InviteExpires, &u.BlockedUntil,
		&u.FailedAttempts, &u.CreatedAt, &u.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if verifiedAt.Valid {
		u.EmailVerifiedAt = &verifiedAt.Time
	}
	u.DepartmentID = deptID
	u.EmployeeID = empID
	return &u, nil
}

// GetUserByEmail возвращает пользователя по email или nil.
func (r *Repository) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	q := `SELECT ` + userSelectColumns + `
	      FROM auth.users WHERE email = $1 ORDER BY enterprise_id LIMIT 1`

	u, err := scanUser(r.db.QueryRowContext(ctx, q, email))
	if err != nil {
		return nil, fmt.Errorf("GetUserByEmail: %w", err)
	}
	return u, nil
}

// GetUserByID возвращает пользователя по id или nil.
func (r *Repository) GetUserByID(ctx context.Context, id string) (*User, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	q := `SELECT ` + userSelectColumns + `
	      FROM auth.users WHERE id = $1 LIMIT 1`

	u, err := scanUser(r.db.QueryRowContext(ctx, q, id))
	if err != nil {
		return nil, fmt.Errorf("GetUserByID: %w", err)
	}
	return u, nil
}

// ListUsersByEnterprise возвращает пользователей предприятия для раздела
// «Пользователи и роли» (п. 4.2.1). ФИО берётся из карточки сотрудника.
func (r *Repository) ListUsersByEnterprise(ctx context.Context, enterpriseID string) ([]UserListItem, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	q := `SELECT u.id, u.email, COALESCE(e.full_name, ''), u.role::text, u.status::text,
	       u.two_fa_enabled, u.department_id::text, COALESCE(d.name, ''),
	       u.invited_at, u.invite_expires, u.created_at
	       FROM auth.users u
	       LEFT JOIN hr.employees e ON e.id = u.employee_id
	       LEFT JOIN hr.departments d ON d.id = u.department_id
	       WHERE u.enterprise_id = $1
	       ORDER BY u.created_at`

	rows, err := r.db.QueryContext(ctx, q, enterpriseID)
	if err != nil {
		return nil, fmt.Errorf("ListUsersByEnterprise: %w", err)
	}
	defer rows.Close()

	items := make([]UserListItem, 0)
	for rows.Next() {
		var it UserListItem
		if err := rows.Scan(
			&it.ID, &it.Email, &it.FullName, &it.Role, &it.Status,
			&it.TwoFAEnabled, &it.DepartmentID, &it.Department,
			&it.InvitedAt, &it.InviteExpires, &it.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("ListUsersByEnterprise scan: %w", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ListUsersByEnterprise rows: %w", err)
	}
	return items, nil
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

// CheckExists проверяет существование пользователя по email.
func (r *Repository) CheckExists(ctx context.Context, email string) (bool, error) {
	if r.db == nil {
		return false, fmt.Errorf("БД не инициализирована")
	}
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM auth.users WHERE email = $1`, email).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("CheckExists: %w", err)
	}
	return count > 0, nil
}

// CreateUser создаёт пользователя в транзакции.
func (r *Repository) CreateUser(ctx context.Context, tx *sql.Tx, u *User) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	if u.ID == "" {
		u.ID = uuid.New().String()
	}

	q := `INSERT INTO auth.users
		(id, enterprise_id, email, password_hash, role, status,
		 two_fa_enabled, email_confirmed, department_id, employee_id, invited_at, invite_expires)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`
	_, err := tx.ExecContext(ctx, q,
		u.ID, u.EnterpriseID, u.Email, nullIfEmpty(u.PasswordHash),
		u.Role, u.Status, u.TwoFAEnabled, u.EmailConfirmed,
		u.DepartmentID, u.EmployeeID,
		u.InvitedAt, u.InviteExpires)
	return err
}

// nullIfEmpty возвращает NULL для пустой строки (используется для
// необязательного password_hash у аккаунтов, вошедших по коду на email).
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// IncrementFailedAttempts увеличивает счётчик неудачных попыток входа.
func (r *Repository) IncrementFailedAttempts(ctx context.Context, tx *sql.Tx, userID string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	_, err := tx.ExecContext(ctx,
		`UPDATE auth.users SET failed_attempts = failed_attempts + 1,
			blocked_until = CASE WHEN failed_attempts + 1 >= 5 THEN NOW() + INTERVAL '15 minutes' ELSE NULL END
		WHERE id = $1`, userID)
	return err
}

// ResetFailedAttempts сбрасывает счётчик и снимает блокировку.
func (r *Repository) ResetFailedAttempts(ctx context.Context, tx *sql.Tx, userID string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	_, err := tx.ExecContext(ctx,
		`UPDATE auth.users SET failed_attempts = 0, blocked_until = NULL WHERE id = $1`, userID)
	return err
}

// GetEnterpriseName возвращает имя предприятия по id.
func (r *Repository) GetEnterpriseName(ctx context.Context, enterpriseID string) (string, error) {
	if r.db == nil {
		return "", fmt.Errorf("БД не инициализирована")
	}
	var name string
	err := r.db.QueryRowContext(ctx,
		`SELECT name FROM enterprise.enterprises WHERE id = $1`, enterpriseID).Scan(&name)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("GetEnterpriseName: %w", err)
	}
	return name, nil
}

// BeginTx начинает транзакцию.
func (r *Repository) BeginTx(ctx context.Context) (*sql.Tx, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	return r.db.BeginTx(ctx, nil)
}

// SetLockoutTime — вспомогательная обёртка (используется в тестах).
func (r *Repository) SetLockoutTime(ctx context.Context, tx *sql.Tx, userID string, until time.Time) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	_, err := tx.ExecContext(ctx,
		`UPDATE auth.users SET blocked_until = $1, failed_attempts = 0 WHERE id = $2`, until, userID)
	return err
}

// ─────────────────────────────────────────────────────────────────────────
// OTP-коды входа по email (п. 4.6, ТЗ 00_Изменение_системы_входа)
// ─────────────────────────────────────────────────────────────────────────

// CreateOTP сохраняет одноразовый код в транзакции.
func (r *Repository) CreateOTP(ctx context.Context, tx *sql.Tx, o *OTPCode) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	if o.ID == "" {
		o.ID = uuid.New().String()
	}
	q := `INSERT INTO auth.otp_codes (id, enterprise_id, user_id, code_hash, purpose, channel, expires_at)
	      VALUES ($1, $2, $3, $4, $5::auth.otp_purpose, $6, $7)`
	_, err := tx.ExecContext(ctx, q, o.ID, o.EnterpriseID, o.UserID,
		o.CodeHash, o.Purpose, o.Channel, o.ExpiresAt)
	return err
}

// GetActiveOTP возвращает последний непросроченный код пользователя для цели
// или nil. Возвращается только неиспользованный код с истёкшим сроком ещё.
func (r *Repository) GetActiveOTP(ctx context.Context, userID, purpose string) (*OTPCode, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	q := `SELECT id, enterprise_id, user_id, code_hash, purpose::text, COALESCE(channel,''),
	       used, expires_at, created_at
	      FROM auth.otp_codes
	      WHERE user_id = $1 AND purpose = $2::auth.otp_purpose
	        AND used = FALSE AND expires_at > NOW()
	      ORDER BY created_at DESC LIMIT 1`
	var o OTPCode
	err := r.db.QueryRowContext(ctx, q, userID, purpose).Scan(
		&o.ID, &o.EnterpriseID, &o.UserID, &o.CodeHash, &o.Purpose, &o.Channel,
		&o.Used, &o.ExpiresAt, &o.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetActiveOTP: %w", err)
	}
	return &o, nil
}

// MarkOTPUsed помечает код использованным (одноразовое применение).
func (r *Repository) MarkOTPUsed(ctx context.Context, tx *sql.Tx, id string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	_, err := tx.ExecContext(ctx, `UPDATE auth.otp_codes SET used = TRUE WHERE id = $1`, id)
	return err
}

// CountRecentOTPSent возвращает число кодов, отправленных пользователю за час.
// Используется для лимита «не более 5 раз в час» (п. 4.6).
func (r *Repository) CountRecentOTPSent(ctx context.Context, userID, purpose string) (int, error) {
	if r.db == nil {
		return 0, fmt.Errorf("БД не инициализирована")
	}
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM auth.otp_codes
		 WHERE user_id = $1 AND purpose = $2::auth.otp_purpose
		   AND created_at > NOW() - INTERVAL '1 hour'`,
		userID, purpose).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("CountRecentOTPSent: %w", err)
	}
	return n, nil
}

// LastOTPSentAt возвращает время последней отправки кода пользователю.
func (r *Repository) LastOTPSentAt(ctx context.Context, userID, purpose string) (*time.Time, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	var t sql.NullTime
	err := r.db.QueryRowContext(ctx,
		`SELECT MAX(created_at) FROM auth.otp_codes
		 WHERE user_id = $1 AND purpose = $2::auth.otp_purpose`,
		userID, purpose).Scan(&t)
	if err != nil {
		return nil, fmt.Errorf("LastOTPSentAt: %w", err)
	}
	if !t.Valid {
		return nil, nil
	}
	return &t.Time, nil
}

// ─────────────────────────────────────────────────────────────────────────
// OTP-коды подтверждения регистрации (ключ по email; аккаунта ещё нет)
// ─────────────────────────────────────────────────────────────────────────

// CreateOTPByEmail сохраняет регистрационный код (purpose='registration'),
// привязанный к email, в транзакции. user_id пуст, enterprise_id — sandbox.
func (r *Repository) CreateOTPByEmail(ctx context.Context, tx *sql.Tx, o *OTPCode) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	if o.ID == "" {
		o.ID = uuid.New().String()
	}
	if o.EnterpriseID == "" {
		o.EnterpriseID = sandboxEnterpriseID
	}
	q := `INSERT INTO auth.otp_codes (id, enterprise_id, user_id, code_hash, purpose, channel, email, expires_at)
	      VALUES ($1, $2, NULL, $3, $4::auth.otp_purpose, $5, $6, $7)`
	_, err := tx.ExecContext(ctx, q, o.ID, o.EnterpriseID, o.CodeHash, o.Purpose, o.Channel, o.Email, o.ExpiresAt)
	if err != nil {
		return fmt.Errorf("CreateOTPByEmail: %w", err)
	}
	return nil
}

// GetActiveOTPByEmail возвращает активный (неиспользованный, непросроченный)
// регистрационный код по email или nil.
func (r *Repository) GetActiveOTPByEmail(ctx context.Context, email, purpose string) (*OTPCode, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	q := `SELECT id, COALESCE(enterprise_id::text,''), COALESCE(user_id::text,''), code_hash, purpose::text,
	       COALESCE(channel,''), COALESCE(email,''), used, expires_at, created_at
	      FROM auth.otp_codes
	      WHERE email = $1 AND purpose = $2::auth.otp_purpose
	        AND used = FALSE AND expires_at > NOW()
	      ORDER BY created_at DESC LIMIT 1`
	var o OTPCode
	err := r.db.QueryRowContext(ctx, q, email, purpose).Scan(
		&o.ID, &o.EnterpriseID, &o.UserID, &o.CodeHash, &o.Purpose, &o.Channel,
		&o.Email, &o.Used, &o.ExpiresAt, &o.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetActiveOTPByEmail: %w", err)
	}
	return &o, nil
}

// CountRecentOTPSentByEmail — число кодов, отправленных на email за час.
func (r *Repository) CountRecentOTPSentByEmail(ctx context.Context, email, purpose string) (int, error) {
	if r.db == nil {
		return 0, fmt.Errorf("БД не инициализирована")
	}
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM auth.otp_codes
		 WHERE email = $1 AND purpose = $2::auth.otp_purpose
		   AND created_at > NOW() - INTERVAL '1 hour'`,
		email, purpose).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("CountRecentOTPSentByEmail: %w", err)
	}
	return n, nil
}

// LastOTPSentAtByEmail — время последней отправки кода на email.
func (r *Repository) LastOTPSentAtByEmail(ctx context.Context, email, purpose string) (*time.Time, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	var t sql.NullTime
	err := r.db.QueryRowContext(ctx,
		`SELECT MAX(created_at) FROM auth.otp_codes
		 WHERE email = $1 AND purpose = $2::auth.otp_purpose`,
		email, purpose).Scan(&t)
	if err != nil {
		return nil, fmt.Errorf("LastOTPSentAtByEmail: %w", err)
	}
	if !t.Valid {
		return nil, nil
	}
	return &t.Time, nil
}

// GetUserForOTP позволяет привязать OTP-код к account; возвращает enterprise_id.
// Здесь вспомогательный доступ к sandbox-тенанту для создания draft-аккаунта.
func (r *Repository) SandboxEnterpriseID() string { return sandboxEnterpriseID }

// AttachUserToEnterprise переводит draft-пользователя в реальный тенант при
// привязке («Черновик → Пробный»): меняет enterprise_id, статус на active,
// роль и подразделение-корень.
func (r *Repository) AttachUserToEnterprise(ctx context.Context, tx *sql.Tx,
	userID, enterpriseID, role string, departmentID *string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	q := `UPDATE auth.users SET
	        enterprise_id = $2, status = 'active', role = $3::auth.user_role,
	        department_id = $4::uuid, failed_attempts = 0, blocked_until = NULL
	      WHERE id = $1`
	_, err := tx.ExecContext(ctx, q, userID, enterpriseID, role, departmentID)
	return err
}

// UpdatePassword задаёт пароль пользователю (hash). Используется для штатного
// входа по паролю после входа по одноразовому коду.
func (r *Repository) UpdatePassword(ctx context.Context, userID, hash string) error {
	if r.db == nil {
		return fmt.Errorf("БД не инициализирована")
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE auth.users SET password_hash = $2, updated_at = NOW() WHERE id = $1`,
		userID, hash)
	if err != nil {
		return fmt.Errorf("UpdatePassword: %w", err)
	}
	return nil
}

// UpdatePasswordTx задаёт пароль пользователю внутри транзакции (используется для
// сброса пароля по ссылке, вместе с пометкой одноразового токена).
func (r *Repository) UpdatePasswordTx(ctx context.Context, tx *sql.Tx, userID, hash string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	_, err := tx.ExecContext(ctx,
		`UPDATE auth.users SET password_hash = $2, updated_at = NOW() WHERE id = $1`,
		userID, hash)
	if err != nil {
		return fmt.Errorf("UpdatePasswordTx: %w", err)
	}
	return nil
}

// ─────────────────────────────────────────────────────────────────────────
// Email-токены (подтверждение почты / сброс пароля)
// ─────────────────────────────────────────────────────────────────────────

// CreateEmailToken сохраняет одноразовый email-токен в транзакции.
func (r *Repository) CreateEmailToken(ctx context.Context, tx *sql.Tx, t *EmailToken) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	if t.ID == "" {
		t.ID = uuid.New().String()
	}
	q := `INSERT INTO auth.email_tokens (id, user_id, token_hash, purpose, expires_at)
	      VALUES ($1, $2, $3, $4::auth.email_token_purpose, $5)`
	_, err := tx.ExecContext(ctx, q, t.ID, t.UserID, t.TokenHash, t.Purpose, t.ExpiresAt)
	if err != nil {
		return fmt.Errorf("CreateEmailToken: %w", err)
	}
	return nil
}

// GetActiveEmailToken возвращает последний неиспользованный и непросроченный
// email-токен пользователя для цели или nil.
func (r *Repository) GetActiveEmailToken(ctx context.Context, userID, purpose string) (*EmailToken, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	q := `SELECT id, user_id, token_hash, purpose::text, used, expires_at, created_at
	      FROM auth.email_tokens
	      WHERE user_id = $1 AND purpose = $2::auth.email_token_purpose
	        AND used = FALSE AND expires_at > NOW()
	      ORDER BY created_at DESC LIMIT 1`
	var t EmailToken
	err := r.db.QueryRowContext(ctx, q, userID, purpose).Scan(
		&t.ID, &t.UserID, &t.TokenHash, &t.Purpose, &t.Used, &t.ExpiresAt, &t.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetActiveEmailToken: %w", err)
	}
	return &t, nil
}

// MarkEmailTokenUsed помечает email-токен использованным (одноразовое применение).
func (r *Repository) MarkEmailTokenUsed(ctx context.Context, tx *sql.Tx, id string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	_, err := tx.ExecContext(ctx, `UPDATE auth.email_tokens SET used = TRUE WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("MarkEmailTokenUsed: %w", err)
	}
	return nil
}

// InvalidateEmailTokens анулирует все неиспользованные email-токены пользователя
// для цели (например, все ссылки сброса пароля после смены пароля).
func (r *Repository) InvalidateEmailTokens(ctx context.Context, userID, purpose string) error {
	if r.db == nil {
		return fmt.Errorf("БД не инициализирована")
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE auth.email_tokens SET used = TRUE
		 WHERE user_id = $1 AND purpose = $2::auth.email_token_purpose AND used = FALSE`,
		userID, purpose)
	if err != nil {
		return fmt.Errorf("InvalidateEmailTokens: %w", err)
	}
	return nil
}

// MarkEmailConfirmed подтверждает email пользователя.
func (r *Repository) MarkEmailConfirmed(ctx context.Context, tx *sql.Tx, userID string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	_, err := tx.ExecContext(ctx,
		`UPDATE auth.users SET email_confirmed = TRUE, email_verified_at = NOW()
		 WHERE id = $1`, userID)
	if err != nil {
		return fmt.Errorf("MarkEmailConfirmed: %w", err)
	}
	return nil
}
