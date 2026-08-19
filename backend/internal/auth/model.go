// Package auth содержит модель аутентификации и DTO.
package auth

import "time"

// Роли пользователей.
const (
	RoleEnterpriseAdmin = "enterprise_admin"
	RoleHrSpecialist    = "hr_specialist"
	RoleDepartmentHead  = "department_head"
	RoleEmployee        = "employee"
)

// Статусы пользователей.
const (
	UserStatusInvited = "invited"
	UserStatusActive  = "active"
	UserStatusBlocked = "blocked"
	// UserStatusDraft — «Попробовать»: пользователь без своего предприятия,
	// привязан к единому системному sandbox-тенанту.
	UserStatusDraft = "draft"
)

// sandboxEnterpriseID — зарезервированный id единого системного sandbox-тенанта
// (миграция 000035). К нему привязываются все draft-пользователи, поэтому
// enterprise_id остаётся NOT NULL и существующий скоупинг не ломается.
const sandboxEnterpriseID = "00000000-0000-0000-0000-000000000001"

// User (auth.users) — учётная запись.
type User struct {
	ID             string     `json:"id"`
	EnterpriseID   string     `json:"enterprise_id"`
	Email          string     `json:"email"`
	PasswordHash   string     `json:"-"` // никогда не отдаём наружу
	Role           string     `json:"role"`
	Status         string     `json:"status"`
	TwoFAEnabled   bool       `json:"two_fa_enabled"`
	TwoFAChannel   string     `json:"two_fa_channel,omitempty"`
	EmailConfirmed bool       `json:"email_confirmed"`
	EmailVerifiedAt *time.Time `json:"email_verified_at,omitempty"`
	DepartmentID   *string    `json:"department_id,omitempty"`
	EmployeeID     *string    `json:"employee_id,omitempty"` // hr.employees.id; NULL у приглашённых
	InvitedAt      *time.Time `json:"invited_at,omitempty"`
	InviteExpires  *time.Time `json:"invite_expires,omitempty"`
	BlockedUntil   *time.Time `json:"blocked_until,omitempty"`
	FailedAttempts int        `json:"failed_attempts"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// View — краткое представление пользователя для API-ответов.
type View struct {
	ID             string `json:"id"`
	Email          string `json:"email"`
	Role           string `json:"role"`
	Status         string `json:"status"`
	EnterpriseID   string `json:"enterprise_id"`
	EnterpriseName string `json:"enterprise_name"`
}

// UserListItem — строка списка «Пользователи и роли» (п. 4.2.1).
// ФИО подтягивается из hr.employees — в auth.users ПДн не дублируются.
type UserListItem struct {
	ID            string     `json:"id"`
	Email         string     `json:"email"`
	FullName      string     `json:"full_name"` // пусто у приглашённых без карточки
	Role          string     `json:"role"`
	Status        string     `json:"status"`
	TwoFAEnabled  bool       `json:"two_fa_enabled"`
	DepartmentID  *string    `json:"department_id,omitempty"`
	Department    string     `json:"department,omitempty"` // наименование для отображения
	InvitedAt     *time.Time `json:"invited_at,omitempty"`
	InviteExpires *time.Time `json:"invite_expires,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

// ─────────────────────────────────────────────────────────────────────────
// DTO для API
// ─────────────────────────────────────────────────────────────────────────

// LoginRequest — запрос на вход.
type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// RegisterRequest — запрос на регистрацию предприятия + первого админа.
type RegisterRequest struct {
	Email         string `json:"email" binding:"required,email"`
	Password      string `json:"password" binding:"required"`
	AdminFullName string `json:"adminFullName" binding:"required"`
	AdminPhone    string `json:"adminPhone" binding:"required"`

	EnterpriseName string `json:"enterpriseName" binding:"required"`
	INN            string `json:"inn" binding:"required"`
	OGRN           string `json:"ogrn,omitempty"`
	LegalAddress   string `json:"legalAddress,omitempty"`
	ActualAddress  string `json:"actualAddress,omitempty"`
	Industry       string `json:"industry,omitempty"`
	ContactPhone   string `json:"contactPhone,omitempty"`
	ContactEmail   string `json:"contactEmail,omitempty"`

	BIK                  string `json:"bik,omitempty"`
	BankName             string `json:"bankName,omitempty"`
	CorrespondentAccount string `json:"correspondentAccount,omitempty"`
	CheckingAccount      string `json:"checkingAccount,omitempty"`
	RecipientINN         string `json:"recipientInn,omitempty"`
	RecipientName        string `json:"recipientName,omitempty"`
	KPP                  string `json:"kpp,omitempty"`

	TariffID     string `json:"tariffId,omitempty"`
	PeriodMonths int    `json:"periodMonths,omitempty"`
	AutoRenew    bool   `json:"autoRenew,omitempty"`
}

// TokenResponse — ответ с токенами.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

// PendingConfirmation — флаг, который возвращают эндпоинты регистрации
// (demo/предприятие): аккаунт создан, но email не подтверждён, токены не выданы.
type PendingConfirmation struct {
	PendingConfirmation bool `json:"pending_confirmation"`
}

// LoginResponse — ответ на успешный вход.
type LoginResponse struct {
	TokenResponse
	User *View `json:"user"`
}

// RegisterResult — ответ регистрации (общей и демо-режима): аккаунт создан,
// email не подтверждён, токены не выданы — пользователь должен пройти по ссылке
// подтверждения, затем выполнить вход.
type RegisterResult struct {
	PendingConfirmation bool   `json:"pending_confirmation"`
	Message             string `json:"message"`
}

// RegisterResponse — ответ на успешную регистрацию.
type RegisterResponse struct {
	TokenResponse
	User       *View           `json:"user"`
	Enterprise *enterpriseView `json:"enterprise"`
}

// enterpriseView — локальный тип для избежания циклических импортов.
type enterpriseView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	INN  string `json:"inn"`
}

// RefreshRequest — запрос на обновление токена.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

// CheckUserResponse — ответ на проверку email.
type CheckUserResponse struct {
	Exists bool `json:"exists"`
}

// DemoRegisterRequest — классическая регистрация нового пользователя по паролю,
// подтверждается одноразовым кодом из письма (назначение 'registration').
// Создаётся draft-аккаунт (sandbox, без предприятия) с заданным паролем; после
// успешного подтверждения выписываются токены входа.
type DemoRegisterRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
	Code     string `json:"code" binding:"required"`
}

// EmailRequest — email-адрес (используется для повторной отправки письма
// подтверждения и для запроса сброса пароля).
type EmailRequest struct {
	Email string `json:"email" binding:"required,email"`
}

// ResetPasswordRequest — смена пароля по одноразовому токену сброса.
type ResetPasswordRequest struct {
	Token    string `json:"token" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// CompleteRegistrationRequest — привязка draft-пользователя к реальному
// предприятию («Черновик → Пробный»). ЕГРЮЛ-проверка ИНН обязательна.
type CompleteRegistrationRequest struct {
	EnterpriseName string `json:"enterpriseName" binding:"required"`
	INN            string `json:"inn" binding:"required"`
	OGRN           string `json:"ogrn,omitempty"`
	LegalAddress   string `json:"legalAddress,omitempty"`
	ActualAddress  string `json:"actualAddress,omitempty"`
	Industry       string `json:"industry,omitempty"`
	ContactPhone   string `json:"contactPhone,omitempty"`
	ContactEmail   string `json:"contactEmail,omitempty"`
	AdminFullName  string `json:"adminFullName,omitempty"`
}

// OTPCode (auth.otp_codes) — одноразовый код входа.
type OTPCode struct {
	ID           string
	EnterpriseID string
	UserID       string
	Email        string // ключ регистрационного кода (purpose='registration')
	CodeHash     string
	Purpose      string
	Channel      string
	Used         bool
	ExpiresAt    time.Time
	CreatedAt    time.Time
}

// Назначение email-токенов (подтверждение почты / сброс пароля).
const (
	EmailTokenPurposeConfirmation = "email_confirmation"
	EmailTokenPurposePasswordReset = "password_reset"
)

// EmailToken (auth.email_tokens) — одноразовый токен для подтверждения email
// или сброса пароля. Хранится только как SHA-256 хеш.
type EmailToken struct {
	ID        string
	UserID    string
	TokenHash string
	Purpose   string
	Used      bool
	ExpiresAt time.Time
	CreatedAt time.Time
}

// SetPasswordRequest — установка/смена пароля для штатного входа.
// Для аккаунта без пароля (вошёл по коду) currentPassword не требуется.
type SetPasswordRequest struct {
	Password        string `json:"password" binding:"required"`
	CurrentPassword string `json:"currentPassword"`
}
