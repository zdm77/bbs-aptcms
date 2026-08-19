// Package platform содержит администрирование продукта: учётные записи
// оператора платформы и надарендаторские операции над предприятиями.
package platform

import "time"

// Роли оператора (значения ENUM platform.operator_role).
const (
	RoleSuperadmin = "superadmin"
	RoleSupport    = "support"
	RoleReadonly   = "readonly"
)

// Действия для platform.audit_log.
const (
	ActionBootstrap          = "operator_bootstrap"
	ActionLogin              = "operator_login"
	ActionEnterpriseUpdated  = "enterprise_updated"
	ActionEnterpriseDeleted  = "enterprise_deleted"
	ActionEmployeeUpdated    = "employee_updated"
	ActionEmployeeDeleted    = "employee_deleted"
	ActionUserPasswordReset  = "user_password_reset"
	ActionUserDeleted        = "user_deleted"
	ActionSettingsUpdated    = "settings_updated"
)

// Operator (platform.operators) — учётная запись оператора платформы.
type Operator struct {
	ID                 string     `json:"id"`
	Email              string     `json:"email"`
	PasswordHash       string     `json:"-"`
	FullName           string     `json:"fullName,omitempty"`
	Role               string     `json:"role"`
	IsActive           bool       `json:"isActive"`
	MustChangePassword bool       `json:"mustChangePassword"`
	FailedAttempts     int        `json:"-"`
	BlockedUntil       *time.Time `json:"-"`
	LastLoginAt        *time.Time `json:"lastLoginAt,omitempty"`
	CreatedAt          time.Time  `json:"createdAt"`
}

// OperatorView — представление оператора для API.
type OperatorView struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	FullName string `json:"fullName,omitempty"`
	Role     string `json:"role"`
}

// ─────────────────────────────────────────────────────────────────────────
// Аутентификация
// ─────────────────────────────────────────────────────────────────────────

// BootstrapStatus — нужен ли первичный запуск.
type BootstrapStatus struct {
	NeedsSetup bool `json:"needsSetup"`
}

// BootstrapRequest — создание первого оператора.
type BootstrapRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
	FullName string `json:"fullName"`
}

// LoginRequest — вход оператора.
type LoginRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// LoginResponse — ответ на успешный вход.
type LoginResponse struct {
	AccessToken string        `json:"accessToken"`
	Operator    *OperatorView `json:"operator"`
}

// ─────────────────────────────────────────────────────────────────────────
// Предприятия
// ─────────────────────────────────────────────────────────────────────────

// EnterpriseListItem — строка реестра предприятий.
type EnterpriseListItem struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	INN              string     `json:"inn"`
	ContactEmail     string     `json:"contactEmail,omitempty"`
	RegistrationDate time.Time  `json:"registrationDate"`
	TrialEndsAt      *time.Time `json:"trialEndsAt,omitempty"`
	UserCount        int        `json:"userCount"`
	EmployeeCount    int        `json:"employeeCount"`
	DepartmentCount  int        `json:"departmentCount"`
}

// EnterpriseDetails — вкладка «Основные сведения».
type EnterpriseDetails struct {
	ID                string     `json:"id"`
	Name              string     `json:"name"`
	INN               string     `json:"inn"`
	OGRN              string     `json:"ogrn"`
	LegalAddress      string     `json:"legalAddress"`
	ActualAddress     string     `json:"actualAddress"`
	Industry          string     `json:"industry"`
	ContactPersonName string     `json:"contactPersonName"`
	ContactPhone      string     `json:"contactPhone"`
	ContactEmail      string     `json:"contactEmail"`
	LogoURL           string     `json:"logoUrl,omitempty"`
	Timezone          string     `json:"timezone"`
	Language          string     `json:"language"`
	RegistrationDate  time.Time  `json:"registrationDate"`
	TrialEndsAt       *time.Time `json:"trialEndsAt,omitempty"`
	TariffName        string     `json:"tariffName,omitempty"`
	UserCount         int        `json:"userCount"`
	EmployeeCount     int        `json:"employeeCount"`
	DepartmentCount   int        `json:"departmentCount"`
}

// EnterpriseUpdateRequest — правка основных сведений.
type EnterpriseUpdateRequest struct {
	Name              string `json:"name" binding:"required"`
	OGRN              string `json:"ogrn"`
	LegalAddress      string `json:"legalAddress"`
	Industry          string `json:"industry"`
	ContactPersonName string `json:"contactPersonName"`
	ContactPhone      string `json:"contactPhone"`
	ContactEmail      string `json:"contactEmail"`
}

// ─────────────────────────────────────────────────────────────────────────
// Сотрудники и учётные записи
// ─────────────────────────────────────────────────────────────────────────

// EmployeeItem — строка вкладки «Сотрудники» с учётной записью, если она есть.
type EmployeeItem struct {
	ID           string    `json:"id"`
	FullName     string    `json:"fullName"`
	TabNumber    string    `json:"tabNumber"`
	Phone        string    `json:"phone"`
	Email        string    `json:"email"`
	Position     string    `json:"position"`
	PositionID   string    `json:"positionId"`
	Department   string    `json:"department"`
	DepartmentID string    `json:"departmentId"`
	HireDate     time.Time `json:"hireDate"`
	Status       string    `json:"status"`

	// Учётная запись в auth.users, связанная через employee_id.
	AccountID    string `json:"accountId,omitempty"`
	AccountEmail string `json:"accountEmail,omitempty"`
	AccountRole  string `json:"accountRole,omitempty"`
}

// EmployeeUpdateRequest — правка карточки сотрудника оператором.
type EmployeeUpdateRequest struct {
	FullName     string `json:"fullName" binding:"required"`
	TabNumber    string `json:"tabNumber" binding:"required"`
	Phone        string `json:"phone" binding:"required"`
	Email        string `json:"email"`
	PositionID   string `json:"positionId"`
	PositionName string `json:"positionName"`
	DepartmentID string `json:"departmentId" binding:"required"`
	HireDate     string `json:"hireDate" binding:"required"` // YYYY-MM-DD
	Status       string `json:"status"`
}

// UserItem — строка вкладки «Пользователи» карточки предприятия.
// ФИО подтягивается из hr.employees — в auth.users ПДн не дублируются.
type UserItem struct {
	ID            string     `json:"id"`
	Email         string     `json:"email"`
	FullName      string     `json:"fullName,omitempty"`
	Role          string     `json:"role"`
	Status        string     `json:"status"`
	TwoFAEnabled  bool       `json:"twoFAEnabled"`
	Department    string     `json:"department,omitempty"`
	EmployeeID    string     `json:"employeeId,omitempty"`
	InvitedAt     *time.Time `json:"invitedAt,omitempty"`
	InviteExpires *time.Time `json:"inviteExpires,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
}

// PasswordResetRequest — смена пароля учётной записи предприятия.
type PasswordResetRequest struct {
	Password string `json:"password" binding:"required"`
}

// DeleteReport — что именно было удалено.
type DeleteReport struct {
	Deleted map[string]int64 `json:"deleted"`
}
