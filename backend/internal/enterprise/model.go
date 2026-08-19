// Package enterprise содержит модель предприятия и связанные DTO.
package enterprise

import (
	"time"

	"github.com/shopspring/decimal"
)

// FloatDecimal wraps decimal.Decimal for handling monetary values.
// Serializes to JSON as a number (not string) for frontend compatibility.
type FloatDecimal struct {
	decimal.Decimal
}

// MarshalJSON serializes FloatDecimal as a JSON number.
func (f FloatDecimal) MarshalJSON() ([]byte, error) {
	if f.Decimal.IsZero() {
		return []byte("0"), nil
	}
	// Use String() and let Go encode it as a number
	return []byte(f.Decimal.String()), nil
}

// UnmarshalJSON deserializes FloatDecimal from JSON number or string.
func (f *FloatDecimal) UnmarshalJSON(data []byte) error {
	return f.Decimal.UnmarshalJSON(data)
}

// Float64 returns the decimal value as float64.
func (f FloatDecimal) Float64() float64 {
	return f.Decimal.InexactFloat64()
}

// IntPart returns the integer part of the decimal as int64.
func (f FloatDecimal) IntPart() int64 {
	return f.Decimal.IntPart()
}

// SetFromFloat sets the decimal from a float64 value.
func (f *FloatDecimal) SetFromFloat(val float64) {
	f.Decimal = decimal.NewFromFloat(val)
}

// SetFromString sets the decimal from a string value.
func (f *FloatDecimal) SetFromString(val string) error {
	d, err := decimal.NewFromString(val)
	if err != nil {
		return err
	}
	f.Decimal = d
	return nil
}

// Действия для журнала аудита (значения ENUM auth.audit_action_type).
const (
	ActionProfileUpdated     = "enterprise_profile_updated"
	ActionSettingsUpdated    = "enterprise_settings_updated"
	ActionBankDetailsChanged = "bank_details_changed"
	ActionBankDetailsCreated = "bank_details_created"
	ActionUserRoleChanged    = "user_role_changed"
	ActionUserBlocked        = "user_blocked"
	ActionUserUnblocked      = "user_unblocked"
)

// Enterprise (enterprise.enterprises) — организация-клиент системы.
type Enterprise struct {
	ID                 string     `json:"id"`
	Name               string     `json:"name"`
	INN                string     `json:"inn"`
	OGRN               string     `json:"ogrn,omitempty"`
	LegalAddress       string     `json:"legal_address,omitempty"`
	ActualAddress      string     `json:"actual_address,omitempty"`
	Industry           string     `json:"industry,omitempty"`
	ContactPersonName  string     `json:"contact_person_name,omitempty"`
	ContactPhone       string     `json:"contact_phone,omitempty"`
	ContactEmail       string     `json:"contact_email,omitempty"`
	LogoURL            string     `json:"logo_url,omitempty"`
	Timezone           string     `json:"timezone"`
	Language           string     `json:"language"`
	RegistrationDate   time.Time  `json:"registration_date"`
	TrialEndsAt        *time.Time `json:"trial_ends_at,omitempty"`
	SubscriptionEndsAt *time.Time `json:"subscription_ends_at,omitempty"`
	ReadOnlyUntil      *time.Time `json:"read_only_until,omitempty"`
	AutoRenew          bool       `json:"auto_renew"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// View — краткое представление предприятия для API-ответов.
type View struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	INN  string `json:"inn"`
}

// Tariff (enterprise.tariffs) — тарифный план.
type Tariff struct {
	ID                   string    `json:"id"`
	Name                 string    `json:"name"`
	MaxEmployees         int       `json:"max_employees"`
	MaxStorageMB         int       `json:"max_storage_mb"`
	MaxCampaignsPerMonth int       `json:"max_campaigns_per_month"`
	MaxAIGenerations     int       `json:"max_ai_generations"`
	PeriodMonths         int       `json:"period_months"`
	PriceRub             float64   `json:"price_rub"`
	IsTrial              bool      `json:"is_trial"`
	IsActive             bool      `json:"is_active"`
	CreatedAt            time.Time `json:"created_at"`
}

// Subscription (enterprise.subscriptions) — активная подписка предприятия.
type Subscription struct {
	ID           string    `json:"id"`
	EnterpriseID string    `json:"enterprise_id"`
	TariffID     string    `json:"tariff_id"`
	StartedAt    time.Time `json:"started_at"`
	EndsAt       time.Time `json:"ends_at"`
	AutoRenew    bool      `json:"auto_renew"`
}

// BankDetails (enterprise.bank_details) — банковские реквизиты предприятия.
type BankDetails struct {
	ID                   string    `json:"id"`
	EnterpriseID         string    `json:"enterprise_id"`
	BankName             string    `json:"bank_name"`
	BIK                  string    `json:"bik"`
	CorrespondentAccount string    `json:"correspondent_account"`
	CheckingAccount      string    `json:"checking_account"`
	RecipientName        string    `json:"recipient_name"`
	RecipientINN         string    `json:"recipient_inn"`
	RecipientKPP         string    `json:"recipient_kpp"`
	IsCurrent            bool      `json:"is_current"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

// ─────────────────────────────────────────────────────────────────────────
// DTO для API. Именование полей — camelCase, как в существующих типах
// фронта (frontend/src/sketch/pages/enterprise/types.ts) и в теле
// RegisterRequest домена auth.
// ─────────────────────────────────────────────────────────────────────────

// ProfileResponse — карточка «Профиль предприятия», вкладка «Общие данные».
type ProfileResponse struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	INN               string `json:"inn"`
	OGRN              string `json:"ogrn"`
	LegalAddress      string `json:"legalAddress"`
	ActualAddress     string `json:"actualAddress"`
	Industry          string `json:"industry"`
	ContactPersonName string `json:"contactPersonName"`
	ContactPhone      string `json:"contactPhone"`
	ContactEmail      string `json:"contactEmail"`
	LogoURL           string `json:"logoUrl,omitempty"`
	Timezone          string `json:"timezone"`
	Language          string `json:"language"`

	// Справочная информация для шапки карточки.
	RegistrationDate   time.Time  `json:"registrationDate"`
	TrialEndsAt        *time.Time `json:"trialEndsAt,omitempty"`
	SubscriptionEndsAt *time.Time `json:"subscriptionEndsAt,omitempty"`
	ReadOnly           bool       `json:"readOnly"`
}

// ProfileUpdateRequest — обновление общих данных организации.
// ИНН не изменяется: он уникален и является ключом проверки по ЕГРЮЛ.
type ProfileUpdateRequest struct {
	Name              string `json:"name" binding:"required"`
	OGRN              string `json:"ogrn"`
	LegalAddress      string `json:"legalAddress"`
	ActualAddress     string `json:"actualAddress"`
	Industry          string `json:"industry"`
	ContactPersonName string `json:"contactPersonName"`
	ContactPhone      string `json:"contactPhone"`
	ContactEmail      string `json:"contactEmail"`
}

// SettingsResponse — вкладка «Настройки профиля» (п. 4.2.1).
type SettingsResponse struct {
	Timezone string `json:"timezone"`
	Language string `json:"language"`
	LogoURL  string `json:"logoUrl,omitempty"`
}

// SettingsUpdateRequest — обновление часового пояса и языка.
type SettingsUpdateRequest struct {
	Timezone string `json:"timezone" binding:"required"`
	Language string `json:"language" binding:"required,oneof=ru en"`
}

// BankDetailsResponse — вкладка «Банковские реквизиты».
// Поля получателя исключены: получатель (поставщик) настраивается в суперадминке.
type BankDetailsResponse struct {
	BIK                  string `json:"bik"`
	BankName             string `json:"bankName"`
	CorrespondentAccount string `json:"correspondentAccount"`
	CheckingAccount      string `json:"checkingAccount"`
}

// BankDetailsUpdateRequest — сохранение реквизитов.
type BankDetailsUpdateRequest struct {
	BIK                  string `json:"bik" binding:"required"`
	BankName             string `json:"bankName" binding:"required"`
	CorrespondentAccount string `json:"correspondentAccount" binding:"required"`
	CheckingAccount      string `json:"checkingAccount" binding:"required"`
}

// BankHistoryEntry — строка истории изменений реквизитов (п. 4.2.1, 4.2.13).
type BankHistoryEntry struct {
	ID        int64     `json:"id"`
	Field     string    `json:"field"`
	OldValue  string    `json:"oldValue,omitempty"`
	NewValue  string    `json:"newValue,omitempty"`
	User      string    `json:"user"`
	Role      string    `json:"role"`
	ChangedAt time.Time `json:"changedAt"`
}

// UserListItem — строка вкладки «Пользователи и роли».
// ФИО берётся из hr.employees: в auth.users персональные данные не дублируются.
type UserListItem struct {
	ID            string     `json:"id"`
	Email         string     `json:"email"`
	FullName      string     `json:"fullName"`
	Role          string     `json:"role"`
	Status        string     `json:"status"`
	TwoFaEnabled  bool       `json:"twoFaEnabled"`
	DepartmentID  *string    `json:"departmentId,omitempty"`
	Department    string     `json:"department,omitempty"`
	InvitedAt     *time.Time `json:"invitedAt,omitempty"`
	InviteExpires *time.Time `json:"inviteExpires,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	// Last login: MAX(created_at) of login_success from auth.audit_log.
	LastLogin *time.Time `json:"lastLogin,omitempty"`
}

// UserUpdateRequest — смена роли и/или статуса пользователя.
// Пустое поле означает «не менять».
type UserUpdateRequest struct {
	Role         string  `json:"role"`
	Status       string  `json:"status"`
	DepartmentID *string `json:"departmentId"`
}

// DepartmentOption — элемент списка подразделений для формы приглашения.
type DepartmentOption struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Depth int    `json:"depth"`
}

// BillingDocument (enterprise.billing_documents) — финансовый документ.
type BillingDocument struct {
	ID                     string       `json:"id"`
	EnterpriseID           string       `json:"-"`       // Не отдаём клиенту
	DocType                DocType      `json:"docType"` // invoice, upd, contract, supplement, act
	DocNumber              string       `json:"docNumber"`
	IssuedAt               time.Time    `json:"issuedAt"`
	AmountRub              FloatDecimal `json:"amountRub"`               // Сумма в рублях
	PaymentStatus          string       `json:"paymentStatus"`           // unpaid, partially_paid, paid
	PaidAt                 *time.Time   `json:"paidAt,omitempty"`        // Дата оплаты
	FileURL                string       `json:"-"`                       // Не отдаём клиенту напрямую
	FileName               string       `json:"fileName,omitempty"`      // Имя файла
	FileSizeBytes          *int64       `json:"fileSizeBytes,omitempty"` // Размер файла в байтах
	Comment                string       `json:"comment,omitempty"`
	ParentDocID            string       `json:"parentDocId,omitempty"` // Ссылка на родительский документ
	IsAutoGenerated        bool         `json:"isAutoGenerated"`       // Автогенерируемый документ
	SubscriptionPeriodEnds *time.Time   `json:"-"`                     // Привязка к периоду подписки для автосчёта
	CreatedAt              time.Time    `json:"createdAt"`
	UpdatedAt              time.Time    `json:"updatedAt"`
}

// DocType определяет тип документа.
type DocType string

const (
	DocTypeInvoice    DocType = "invoice"    // Счёт
	DocTypeUPD        DocType = "upd"        // УПД
	DocTypeContract   DocType = "contract"   // Договор
	DocTypeSupplement DocType = "supplement" // Доп. соглашение
	DocTypeAct        DocType = "act"        // Акт
)

// PaymentStatus определяет статус оплаты документа.
type PaymentStatus string

const (
	PaymentStatusUnpaid        PaymentStatus = "unpaid"
	PaymentStatusPartiallyPaid PaymentStatus = "partially_paid"
	PaymentStatusPaid          PaymentStatus = "paid"
)
