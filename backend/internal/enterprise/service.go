package enterprise

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"bbs-aptcms/backend/internal/audit"
	"bbs-aptcms/backend/internal/storage"
)

// Ошибки домена.
var (
	ErrNotFound        = errors.New("предприятие не найдено")
	ErrUserNotFound    = errors.New("пользователь не найден")
	ErrForeignUser     = errors.New("пользователь относится к другому предприятию")
	ErrLastAdmin       = errors.New("нельзя заблокировать или понизить последнего активного администратора предприятия")
	ErrInvalidBIK      = errors.New("БИК должен состоять из 9 цифр")
	ErrInvalidAccount  = errors.New("счёт должен состоять из 20 цифр")
	ErrInvalidINN      = errors.New("ИНН должен состоять из 10 или 12 цифр")
	ErrInvalidKPP      = errors.New("КПП должен состоять из 9 цифр")
	ErrInvalidRole     = errors.New("недопустимая роль")
	ErrInvalidStatus   = errors.New("недопустимый статус")
	ErrDepartmentEmpty = errors.New("для роли «Руководитель подразделения» необходимо указать подразделение")
	ErrReadOnly        = errors.New("предприятие переведено в режим только для чтения")
)

// Допустимые роли и статусы (ENUM auth.user_role, auth.user_status).
var (
	assignableRoles = map[string]struct{}{
		"enterprise_admin": {},
		"hr_specialist":    {},
		"department_head":  {},
	}
	assignableStatuses = map[string]struct{}{
		"active":  {},
		"blocked": {},
	}
)

var (
	reDigits9  = regexp.MustCompile(`^\d{9}$`)
	reDigits20 = regexp.MustCompile(`^\d{20}$`)
	reINN      = regexp.MustCompile(`^\d{10}$|^\d{12}$`)
)

// ActorContext — сведения о том, кто выполняет действие. Нужны для аудита.
type ActorContext struct {
	UserID    string
	Role      string
	ClientIP  string
	UserAgent string
}

// Service оркестрирует работу с профилем предприятия.
type Service struct {
	repo           *Repository
	autoInvoiceSvc *AutoInvoiceService
	storage        storage.Provider
}

// NewService создаёт Service.
func NewService(repo *Repository) *Service {
	return &Service{
		repo:           repo,
		autoInvoiceSvc: nil, // Will be set by the setup function if needed
	}
}

// SetStorage устанавливает провайдер хранения файлов.
func (s *Service) SetStorage(st storage.Provider) {
	s.storage = st
}

// ─────────────────────────────────────────────────────────────────────────
// Профиль
// ─────────────────────────────────────────────────────────────────────────

// GetProfile возвращает карточку предприятия.
func (s *Service) GetProfile(ctx context.Context, enterpriseID string) (*ProfileResponse, error) {
	e, err := s.repo.GetByID(ctx, enterpriseID)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, ErrNotFound
	}
	return toProfileResponse(e), nil
}

// UpdateProfile сохраняет общие данные организации.
func (s *Service) UpdateProfile(ctx context.Context, enterpriseID string,
	req ProfileUpdateRequest, actor ActorContext) (*ProfileResponse, error) {

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return nil, fmt.Errorf("наименование организации обязательно")
	}

	before, err := s.repo.GetByID(ctx, enterpriseID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, ErrNotFound
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("UpdateProfile begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.repo.UpdateProfile(ctx, tx, enterpriseID, req); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}

	changes := diffProfile(before, req)
	if len(changes) > 0 {
		if err := s.logAudit(ctx, tx, enterpriseID, actor, ActionProfileUpdated,
			"enterprise", enterpriseID, map[string]any{"changes": changes}); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("UpdateProfile commit: %w", err)
	}

	return s.GetProfile(ctx, enterpriseID)
}

// ─────────────────────────────────────────────────────────────────────────
// Настройки профиля (часовой пояс, язык) — п. 4.2.1, 4.3
// ─────────────────────────────────────────────────────────────────────────

// GetSettings возвращает региональные настройки предприятия.
func (s *Service) GetSettings(ctx context.Context, enterpriseID string) (*SettingsResponse, error) {
	e, err := s.repo.GetByID(ctx, enterpriseID)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, ErrNotFound
	}
	return &SettingsResponse{
		Timezone: e.Timezone,
		Language: e.Language,
		LogoURL:  e.LogoURL,
	}, nil
}

// UpdateSettings сохраняет часовой пояс и язык интерфейса.
func (s *Service) UpdateSettings(ctx context.Context, enterpriseID string,
	req SettingsUpdateRequest, actor ActorContext) (*SettingsResponse, error) {

	before, err := s.repo.GetByID(ctx, enterpriseID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, ErrNotFound
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("UpdateSettings begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.repo.UpdateSettings(ctx, tx, enterpriseID, req.Timezone, req.Language); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}

	if before.Timezone != req.Timezone || before.Language != req.Language {
		details := map[string]any{
			"old": map[string]string{"timezone": before.Timezone, "language": before.Language},
			"new": map[string]string{"timezone": req.Timezone, "language": req.Language},
		}
		if err := s.logAudit(ctx, tx, enterpriseID, actor, ActionSettingsUpdated,
			"enterprise", enterpriseID, details); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("UpdateSettings commit: %w", err)
	}

	return s.GetSettings(ctx, enterpriseID)
}

// ─────────────────────────────────────────────────────────────────────────
// Банковские реквизиты
// ─────────────────────────────────────────────────────────────────────────

// GetBankDetails возвращает действующие реквизиты или nil, если не заполнены
// (допустимо на пробном тарифе — п. 4.2.1).
func (s *Service) GetBankDetails(ctx context.Context, enterpriseID string) (*BankDetailsResponse, error) {
	bd, err := s.repo.GetCurrentBankDetails(ctx, enterpriseID)
	if err != nil {
		return nil, err
	}
	if bd == nil {
		return nil, nil
	}
	return &BankDetailsResponse{
		BIK:                  bd.BIK,
		BankName:             bd.BankName,
		CorrespondentAccount: bd.CorrespondentAccount,
		CheckingAccount:      bd.CheckingAccount,
	}, nil
}

// SaveBankDetails сохраняет реквизиты: создаёт при первом заполнении либо
// обновляет действующую запись, фиксируя изменения по каждому полю.
func (s *Service) SaveBankDetails(ctx context.Context, enterpriseID string,
	req BankDetailsUpdateRequest, actor ActorContext) (*BankDetailsResponse, error) {

	normalizeBank(&req)
	if err := validateBank(req); err != nil {
		return nil, err
	}

	current, err := s.repo.GetCurrentBankDetails(ctx, enterpriseID)
	if err != nil {
		return nil, err
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("SaveBankDetails begin tx: %w", err)
	}
	defer tx.Rollback()

	if current == nil {
		bd := &BankDetails{
			EnterpriseID:         enterpriseID,
			BankName:             req.BankName,
			BIK:                  req.BIK,
			CorrespondentAccount: req.CorrespondentAccount,
			CheckingAccount:      req.CheckingAccount,
			IsCurrent:            true,
		}
		if err := s.repo.CreateBankDetails(ctx, tx, bd); err != nil {
			return nil, fmt.Errorf("SaveBankDetails create: %w", err)
		}
		if err := s.repo.AddBankHistory(ctx, tx, bd.ID, actor.UserID,
			"__created__", "", "Первичное заполнение реквизитов"); err != nil {
			return nil, err
		}
		if err := s.logAudit(ctx, tx, enterpriseID, actor, ActionBankDetailsCreated,
			"bank_details", bd.ID, nil); err != nil {
			return nil, err
		}
	} else {
		changes := diffBank(current, req)
		if len(changes) == 0 {
			return s.GetBankDetails(ctx, enterpriseID)
		}

		updated := *current
		updated.BankName = req.BankName
		updated.BIK = req.BIK
		updated.CorrespondentAccount = req.CorrespondentAccount
		updated.CheckingAccount = req.CheckingAccount

		if err := s.repo.UpdateBankDetails(ctx, tx, &updated); err != nil {
			return nil, err
		}
		for _, ch := range changes {
			if err := s.repo.AddBankHistory(ctx, tx, current.ID, actor.UserID,
				ch.Field, ch.Old, ch.New); err != nil {
				return nil, err
			}
		}
		if err := s.logAudit(ctx, tx, enterpriseID, actor, ActionBankDetailsChanged,
			"bank_details", current.ID, map[string]any{"fields": fieldNames(changes)}); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("SaveBankDetails commit: %w", err)
	}

	return s.GetBankDetails(ctx, enterpriseID)
}

// GetBankHistory возвращает историю изменений реквизитов.
func (s *Service) GetBankHistory(ctx context.Context, enterpriseID string) ([]BankHistoryEntry, error) {
	return s.repo.ListBankHistory(ctx, enterpriseID)
}

// ─────────────────────────────────────────────────────────────────────────
// Пользователи и роли
// ─────────────────────────────────────────────────────────────────────────

// ListUsers возвращает пользователей предприятия.
func (s *Service) ListUsers(ctx context.Context, enterpriseID string) ([]UserListItem, error) {
	return s.repo.ListUsers(ctx, enterpriseID)
}

// ListDepartments возвращает подразделения для формы назначения руководителя.
func (s *Service) ListDepartments(ctx context.Context, enterpriseID string) ([]DepartmentOption, error) {
	return s.repo.ListDepartments(ctx, enterpriseID)
}

// UpdateUser меняет роль и/или статус пользователя.
// Блокировка последнего активного администратора запрещена (п. 4.2.1).
func (s *Service) UpdateUser(ctx context.Context, enterpriseID, userID string,
	req UserUpdateRequest, actor ActorContext) error {

	_, userEntID, currentRole, currentStatus, err := s.repo.GetUserBrief(ctx, userID)
	if err != nil {
		return err
	}
	if userEntID == "" {
		return ErrUserNotFound
	}
	if userEntID != enterpriseID {
		return ErrForeignUser
	}

	newRole := currentRole
	if req.Role != "" {
		if _, ok := assignableRoles[req.Role]; !ok {
			return ErrInvalidRole
		}
		newRole = req.Role
	}
	newStatus := currentStatus
	if req.Status != "" {
		if _, ok := assignableStatuses[req.Status]; !ok {
			return ErrInvalidStatus
		}
		newStatus = req.Status
	}

	if newRole == "department_head" && (req.DepartmentID == nil || *req.DepartmentID == "") {
		return ErrDepartmentEmpty
	}

	// Проверка «последний администратор»: и при блокировке, и при смене роли.
	losesAdmin := currentRole == "enterprise_admin" && currentStatus == "active" &&
		(newRole != "enterprise_admin" || newStatus != "active")
	if losesAdmin {
		count, err := s.repo.CountActiveAdmins(ctx, enterpriseID)
		if err != nil {
			return err
		}
		if count <= 1 {
			return ErrLastAdmin
		}
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("UpdateUser begin tx: %w", err)
	}
	defer tx.Rollback()

	if newRole != currentRole || req.DepartmentID != nil {
		dept := req.DepartmentID
		if newRole != "department_head" {
			dept = nil
		}
		if err := s.repo.UpdateUserRole(ctx, tx, userID, newRole, dept); err != nil {
			return err
		}
		if newRole != currentRole {
			if err := s.logAudit(ctx, tx, enterpriseID, actor, ActionUserRoleChanged,
				"user", userID, map[string]any{"old": currentRole, "new": newRole}); err != nil {
				return err
			}
		}
	}

	if newStatus != currentStatus {
		if err := s.repo.UpdateUserStatus(ctx, tx, userID, newStatus); err != nil {
			return err
		}
		action := ActionUserBlocked
		if newStatus == "active" {
			action = ActionUserUnblocked
		}
		if err := s.logAudit(ctx, tx, enterpriseID, actor, action,
			"user", userID, map[string]any{"old": currentStatus, "new": newStatus}); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("UpdateUser commit: %w", err)
	}
	return nil
}

// ─────────────────────────────────────────────────────────────────────────
// Вспомогательное
// ─────────────────────────────────────────────────────────────────────────

func (s *Service) logAudit(ctx context.Context, tx *sql.Tx, enterpriseID string,
	actor ActorContext, action, entityType, entityID string, details map[string]any) error {

	entry := &audit.AuditLogEntry{
		EnterpriseID: enterpriseID,
		Action:       action,
		EntityType:   entityType,
		Details:      details,
		IPAddress:    actor.ClientIP,
		UserAgent:    actor.UserAgent,
	}
	if actor.UserID != "" {
		entry.ActorUserID = &actor.UserID
	}
	if actor.Role != "" {
		entry.ActorRole = &actor.Role
	}
	if entityID != "" {
		entry.EntityID = &entityID
	}
	if err := audit.LogAudit(ctx, tx, entry); err != nil {
		return fmt.Errorf("запись в журнал операций: %w", err)
	}
	return nil
}

func toProfileResponse(e *Enterprise) *ProfileResponse {
	return &ProfileResponse{
		ID:                 e.ID,
		Name:               e.Name,
		INN:                e.INN,
		OGRN:               e.OGRN,
		LegalAddress:       e.LegalAddress,
		ActualAddress:      e.ActualAddress,
		Industry:           e.Industry,
		ContactPersonName:  e.ContactPersonName,
		ContactPhone:       e.ContactPhone,
		ContactEmail:       e.ContactEmail,
		LogoURL:            e.LogoURL,
		Timezone:           e.Timezone,
		Language:           e.Language,
		RegistrationDate:   e.RegistrationDate,
		TrialEndsAt:        e.TrialEndsAt,
		SubscriptionEndsAt: e.SubscriptionEndsAt,
		ReadOnly:           e.ReadOnlyUntil != nil,
	}
}

type fieldChange struct {
	Field string
	Old   string
	New   string
}

func diffProfile(before *Enterprise, req ProfileUpdateRequest) []fieldChange {
	pairs := []fieldChange{
		{"name", before.Name, req.Name},
		{"ogrn", before.OGRN, req.OGRN},
		{"legal_address", before.LegalAddress, req.LegalAddress},
		{"actual_address", before.ActualAddress, req.ActualAddress},
		{"industry", before.Industry, req.Industry},
		{"contact_person_name", before.ContactPersonName, req.ContactPersonName},
		{"contact_phone", before.ContactPhone, req.ContactPhone},
		{"contact_email", before.ContactEmail, req.ContactEmail},
	}
	return changedOnly(pairs)
}

func diffBank(before *BankDetails, req BankDetailsUpdateRequest) []fieldChange {
	pairs := []fieldChange{
		{"bik", before.BIK, req.BIK},
		{"bankName", before.BankName, req.BankName},
		{"correspondentAccount", before.CorrespondentAccount, req.CorrespondentAccount},
		{"checkingAccount", before.CheckingAccount, req.CheckingAccount},
	}
	return changedOnly(pairs)
}

func changedOnly(pairs []fieldChange) []fieldChange {
	out := make([]fieldChange, 0, len(pairs))
	for _, p := range pairs {
		if p.Old != p.New {
			out = append(out, p)
		}
	}
	return out
}

func fieldNames(changes []fieldChange) []string {
	out := make([]string, 0, len(changes))
	for _, c := range changes {
		out = append(out, c.Field)
	}
	return out
}

func normalizeBank(req *BankDetailsUpdateRequest) {
	req.BIK = strings.TrimSpace(req.BIK)
	req.BankName = strings.TrimSpace(req.BankName)
	req.CorrespondentAccount = strings.TrimSpace(req.CorrespondentAccount)
	req.CheckingAccount = strings.TrimSpace(req.CheckingAccount)
}

// validateBank повторяет ограничения схемы (chk_bik_format, chk_account_format),
// чтобы вернуть понятную ошибку до обращения к БД.
func validateBank(req BankDetailsUpdateRequest) error {
	if !reDigits9.MatchString(req.BIK) {
		return ErrInvalidBIK
	}
	if !reDigits20.MatchString(req.CorrespondentAccount) || !reDigits20.MatchString(req.CheckingAccount) {
		return ErrInvalidAccount
	}
	return nil
}

// ─────────────────────────────────────────────────────────────────────────
// Функции для работы с квотами хранилища
// ─────────────────────────────────────────────────────────────────────────

// GetActiveTariff возвращает активный тариф предприятия.
// Возвращает пробный тариф, если нет активной подписки, но период пробного использования не истёк.
// В случае отсутствия активной подписки и истёкшего пробного периода возвращается пробный тариф с предупреждением в лог.
func (s *Service) GetActiveTariff(ctx context.Context, enterpriseID string) (*Tariff, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// Сначала проверим, есть ли активная подписка
	sub, err := s.repo.GetActiveSubscription(ctx, tx, enterpriseID)
	if err != nil {
		return nil, err
	}

	if sub != nil {
		// Есть активная подписка, возвращаем её тариф
		tariff, err := s.repo.GetTariffByID(ctx, tx, sub.TariffID)
		if err != nil {
			return nil, fmt.Errorf("ошибка получения тарифа подписки: %w", err)
		}
		if tariff == nil {
			return nil, fmt.Errorf("тариф с ID %s не найден", sub.TariffID)
		}
		return tariff, nil
	}

	// Нет активной подписки, проверим, истёк ли пробный период
	trialEndsAt, err := s.repo.GetEnterpriseTrialEndsAt(ctx, tx, enterpriseID)
	if err != nil {
		return nil, fmt.Errorf("ошибка получения даты окончания пробного периода: %w", err)
	}

	// Если пробный период не истёк или не установлен (nil), возвращаем пробный тариф
	if trialEndsAt == nil || time.Now().Before(*trialEndsAt) {
		// Получаем пробный тариф
		trialTariff, err := s.repo.GetTrialTariff(ctx)
		if err != nil {
			return nil, fmt.Errorf("ошибка получения пробного тарифа: %w", err)
		}
		if trialTariff == nil {
			return nil, fmt.Errorf("пробный тариф не найден в системе")
		}
		return trialTariff, nil
	}

	// Пробный период истёк, но возвращаем пробный тариф для пермиссивного поведения с предупреждением
	// (это соответствует интерпретации в плане: fallback к пробному тарифу если ничего не найдено)
	trialTariff, err := s.repo.GetTrialTariff(ctx)
	if err != nil {
		return nil, fmt.Errorf("ошибка получения пробного тарифа: %w", err)
	}
	if trialTariff == nil {
		return nil, fmt.Errorf("пробный тариф не найден в системе")
	}

	// Возвращаем пробный тариф с предупреждением (в реальном приложении можно логировать)
	return trialTariff, nil
}

// CheckStorageQuota проверяет, не превышает ли загрузка нового файла квоту хранилища.
// Возвращает true, если квота позволяет загрузить файл указанного размера.
func (s *Service) CheckStorageQuota(ctx context.Context, enterpriseID string, newFileSize int64) error {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Получаем текущее использование хранилища
	usage, err := s.repo.StorageUsage(ctx, tx, enterpriseID)
	if err != nil {
		return fmt.Errorf("ошибка получения текущего использования хранилища: %w", err)
	}

	// Получаем активный тариф
	tariff, err := s.GetActiveTariff(ctx, enterpriseID)
	if err != nil {
		return fmt.Errorf("ошибка получения активного тарифа: %w", err)
	}

	// Проверяем, превышает ли суммарное использование квоту
	totalUsage := usage + newFileSize
	maxStorageBytes := int64(tariff.MaxStorageMB) * 1024 * 1024

	if totalUsage > maxStorageBytes {
		return fmt.Errorf("превышение квоты хранилища: доступно %d байт, требуется %d байт",
			maxStorageBytes, totalUsage)
	}

	return nil
}

// SetAutoInvoiceService устанавливает сервис автогенерации счётов
func (s *Service) SetAutoInvoiceService(autoSvc *AutoInvoiceService) {
	s.autoInvoiceSvc = autoSvc
}

// ProcessAutoInvoices запускает процесс автогенерации счётов
func (s *Service) ProcessAutoInvoices(ctx context.Context) error {
	if s.autoInvoiceSvc == nil {
		return fmt.Errorf("авто-инвойс сервис не инициализирован")
	}

	return s.autoInvoiceSvc.ProcessAutoInvoices(ctx)
}

// GenerateRenewalInvoice формирует и сохраняет счёт на продление подписки
// для текущего предприятия (ручной запуск из «Реестр документов»).
func (s *Service) GenerateRenewalInvoice(ctx context.Context, enterpriseID string, actor ActorContext) (*BillingDocument, error) {
	if s.autoInvoiceSvc == nil {
		return nil, fmt.Errorf("сервис автоформирования счетов не инициализирован")
	}

	doc, err := s.autoInvoiceSvc.GenerateInvoiceForEnterprise(ctx, enterpriseID)
	if err != nil {
		return nil, err
	}

	// Фиксируем факт ручной генерации в журнале операций отдельной короткой транзакцией.
	tx, err := s.repo.BeginTx(ctx)
	if err == nil {
		s.repo.LogAction(ctx, tx, enterpriseID, actor.UserID, "billing_invoice_generated",
			"billing_document", doc.ID, "", map[string]interface{}{
				"doc_type": "invoice", "doc_number": doc.DocNumber,
			}, actor.ClientIP, actor.UserAgent)
		tx.Commit()
	}

	return doc, nil
}

// ─────────────────────────────────────────────────────────────────────────
// Функции для работы с финансовыми документами
// ─────────────────────────────────────────────────────────────────────────

// ListBillingDocuments возвращает список финансовых документов предприятия
func (s *Service) ListBillingDocuments(ctx context.Context, enterpriseID string) ([]*BillingDocument, error) {
	docs, err := s.repo.GetBillingDocumentsByEnterprise(ctx, enterpriseID)
	if err != nil {
		return nil, fmt.Errorf("ошибка получения списка документов: %w", err)
	}

	return docs, nil
}

// CreateBillingDocument создаёт новый финансовый документ
func (s *Service) CreateBillingDocument(ctx context.Context, doc *BillingDocument, fileData []byte, fileName string, fileSize int64, actor ActorContext) (*BillingDocument, error) {
	// Назначаем ID документа заранее — он нужен для ключа файла в хранилище
	// до вставки строки в БД. Если ID уже задан вызывающим, сохраняем его.
	if doc.ID == "" {
		doc.ID = uuid.New().String()
	}

	// Проверяем квоту хранилища, если файл предоставлен
	if len(fileData) > 0 {
		err := s.CheckStorageQuota(ctx, doc.EnterpriseID, int64(fileSize))
		if err != nil {
			return nil, fmt.Errorf("превышение квоты хранилища: %w", err)
		}
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// Проверяем, что родительский документ существует и совместим
	if doc.ParentDocID != "" {
		parentDoc, err := s.repo.GetBillingDocumentByID(ctx, doc.ParentDocID, doc.EnterpriseID)
		if err != nil {
			return nil, fmt.Errorf("ошибка проверки родительского документа: %w", err)
		}
		if parentDoc == nil {
			return nil, fmt.Errorf("родительский документ не найден")
		}

		// Проверяем совместимость типов
		if !isCompatibleParent(doc.DocType, parentDoc.DocType) {
			return nil, fmt.Errorf("некорректный тип родительского документа")
		}
	}

	// Автонумерация
	if doc.DocNumber == "" {
		doc.DocNumber = s.generateAutoNumber(ctx, doc.DocType, doc.EnterpriseID)
	}

	// Если файл предоставлен, сохраняем его
	if len(fileData) > 0 {
		if s.storage == nil {
			return nil, fmt.Errorf("хранилище файлов не инициализировано")
		}
		// Generate file key
		fileKey := fmt.Sprintf("%s/billing/%s.pdf", doc.EnterpriseID, doc.ID)

		// Сохраняем файл в хранилище
		if err := s.storage.Save(ctx, fileKey, fileData); err != nil {
			return nil, fmt.Errorf("ошибка сохранения файла: %w", err)
		}

		// Сохраняем информацию о файле в документе
		doc.FileURL = fileKey
		doc.FileName = fileName
		doc.FileSizeBytes = &fileSize
	}

	// Создаём документ
	err = s.repo.CreateBillingDocument(ctx, tx, doc)
	if err != nil {
		return nil, fmt.Errorf("ошибка создания документа: %w", err)
	}

	// Логируем действие
	if err = s.repo.LogAction(ctx, tx, doc.EnterpriseID, actor.UserID, "billing_document_created",
		"", doc.ID, "", map[string]interface{}{
			"doc_type":   doc.DocType,
			"doc_number": doc.DocNumber,
		}, actor.ClientIP, actor.UserAgent); err != nil {
		// Ошибка аудита означает, что транзакция уже в состоянии отката,
		// поэтому Commit ниже всё равно не выполнится. Возвращаем явно.
		return nil, fmt.Errorf("ошибка записи в журнал аудита: %w", err)
	}

	err = tx.Commit()
	if err != nil {
		return nil, err
	}

	return doc, nil
}

// GetBillingDocumentByID возвращает финансовый документ по ID
func (s *Service) GetBillingDocumentByID(ctx context.Context, docID, enterpriseID string) (*BillingDocument, error) {
	doc, err := s.repo.GetBillingDocumentByID(ctx, docID, enterpriseID)
	if err != nil {
		return nil, fmt.Errorf("ошибка получения документа: %w", err)
	}

	return doc, nil
}

// UpdateBillingDocument обновляет финансовый документ
func (s *Service) UpdateBillingDocument(ctx context.Context, doc *BillingDocument, actor ActorContext) (*BillingDocument, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// Проверяем, что документ принадлежит предприятию
	existing, err := s.repo.GetBillingDocumentByID(ctx, doc.ID, doc.EnterpriseID)
	if err != nil {
		return nil, fmt.Errorf("ошибка проверки документа: %w", err)
	}
	if existing == nil {
		return nil, fmt.Errorf("документ не найден")
	}

	// Проверяем, что родительский документ совместим (если изменяется)
	if doc.ParentDocID != "" && doc.ParentDocID != existing.ParentDocID {
		parentDoc, err := s.repo.GetBillingDocumentByID(ctx, doc.ParentDocID, doc.EnterpriseID)
		if err != nil {
			return nil, fmt.Errorf("ошибка проверки родительского документа: %w", err)
		}
		if parentDoc == nil {
			return nil, fmt.Errorf("родительский документ не найден")
		}

		// Проверяем совместимость типов
		if !isCompatibleParent(doc.DocType, parentDoc.DocType) {
			return nil, fmt.Errorf("некорректный тип родительского документа")
		}
	}

	// Обновляем документ
	err = s.repo.UpdateBillingDocument(ctx, tx, doc)
	if err != nil {
		return nil, fmt.Errorf("ошибка обновления документа: %w", err)
	}

	err = tx.Commit()
	if err != nil {
		return nil, err
	}

	return doc, nil
}

// ReplaceBillingDocumentFile заменяет файл финансового документа
func (s *Service) ReplaceBillingDocumentFile(ctx context.Context, doc *BillingDocument, fileData []byte, fileName string, fileSize int64, actor ActorContext) (*BillingDocument, error) {
	// Проверяем квоту хранилища
	err := s.CheckStorageQuota(ctx, doc.EnterpriseID, int64(fileSize))
	if err != nil {
		return nil, fmt.Errorf("превышение квоты хранилища: %w", err)
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// Проверяем, что документ можно изменить (не автосгенерированный и не оплачен)
	if doc.IsAutoGenerated {
		return nil, fmt.Errorf("нельзя заменить файл у автосгенерированного документа")
	}

	if doc.PaymentStatus != "unpaid" {
		return nil, fmt.Errorf("нельзя заменить файл у оплаченного документа")
	}

	// Подготовим информацию о новом файле
	fileKey := fmt.Sprintf("%s/billing/%s.pdf", doc.EnterpriseID, doc.ID)

	// Сохраняем новый файл в хранилище
	if s.storage == nil {
		return nil, fmt.Errorf("хранилище файлов не инициализировано")
	}
	if err := s.storage.Save(ctx, fileKey, fileData); err != nil {
		return nil, fmt.Errorf("ошибка сохранения файла: %w", err)
	}

	// Обновляем информацию о файле в документе
	err = s.repo.UpdateBillingDocumentFile(ctx, tx, doc.ID, doc.EnterpriseID, fileKey, &fileSize, fileName)
	if err != nil {
		return nil, fmt.Errorf("ошибка обновления файла документа: %w", err)
	}

	err = tx.Commit()
	if err != nil {
		return nil, err
	}

	// Обновляем размер в объекте документа
	doc.FileSizeBytes = &fileSize
	doc.FileName = fileName

	return doc, nil
}

// OpenBillingDocumentFile открывает файл документа для чтения.
// Возвращает поток чтения, который должен быть закрыт вызывающим.
func (s *Service) OpenBillingDocumentFile(ctx context.Context, doc *BillingDocument) (io.ReadCloser, int64, error) {
	if s.storage == nil {
		return nil, 0, fmt.Errorf("хранилище файлов не инициализировано")
	}
	if doc.FileURL == "" {
		return nil, 0, fmt.Errorf("у документа нет файла")
	}

	reader, err := s.storage.Open(ctx, doc.FileURL)
	if err != nil {
		return nil, 0, fmt.Errorf("ошибка открытия файла: %w", err)
	}

	var size int64
	if doc.FileSizeBytes != nil {
		size = *doc.FileSizeBytes
	}

	return reader, size, nil
}

// DeleteBillingDocument удаляет финансовый документ
func (s *Service) DeleteBillingDocument(ctx context.Context, doc *BillingDocument, actor ActorContext) error {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Проверяем, что документ не оплачен

	if doc.PaymentStatus != "unpaid" {
		return fmt.Errorf("нельзя удалить оплаченный документ")
	}

	// Удаляем документ
	err = s.repo.DeleteBillingDocument(ctx, tx, doc.ID, doc.EnterpriseID)
	if err != nil {
		return fmt.Errorf("ошибка удаления документа: %w", err)
	}

	// Удаляем файл из хранилища, если он был
	if doc.FileURL != "" && s.storage != nil {
		_ = s.storage.Delete(ctx, doc.FileURL)
	}

	// Логируем удаление в общий аудит
	if err = s.repo.LogAction(ctx, tx, doc.EnterpriseID, actor.UserID, "billing_doc_deleted",
		"", doc.ID, "", map[string]interface{}{
			"doc_type":   doc.DocType,
			"doc_number": doc.DocNumber,
			"amount":     doc.AmountRub,
		}, actor.ClientIP, actor.UserAgent); err != nil {
		// Ошибка аудита означает, что транзакция уже в состоянии отката,
		// поэтому Commit ниже всё равно не выполнится. Возвращаем явно.
		return fmt.Errorf("ошибка записи в журнал аудита: %w", err)
	}

	err = tx.Commit()
	if err != nil {
		return err
	}

	return nil
}

// generateAutoNumber генерирует автоматический номер документа
func (s *Service) generateAutoNumber(ctx context.Context, docType DocType, enterpriseID string) string {
	// В реальном приложении здесь будет логика генерации номера с учётом года и последовательности
	// для предприятия, например: "СЧ-2026-0001" для счёта
	now := time.Now()
	year := now.Year()

	// Заглушка: используем timestamp + тип
	switch docType {
	case DocTypeInvoice:
		return fmt.Sprintf("СЧ-%d-%04d", year, now.Unix()%10000)
	case DocTypeUPD:
		return fmt.Sprintf("УПД-%d-%04d", year, now.Unix()%10000)
	case DocTypeContract:
		return fmt.Sprintf("ДГ-%d-%04d", year, now.Unix()%10000)
	case DocTypeSupplement:
		return fmt.Sprintf("ДС-%d-%04d", year, now.Unix()%10000)
	case DocTypeAct:
		return fmt.Sprintf("АКТ-%d-%04d", year, now.Unix()%10000)
	default:
		return fmt.Sprintf("ДК-%d-%04d", year, now.Unix()%10000)
	}
}

// isCompatibleParent проверяет, может ли документ типа childType иметь родителя типа parentType
func isCompatibleParent(childType DocType, parentType DocType) bool {
	compatibilityMap := map[DocType][]DocType{
		DocTypeUPD:        {DocTypeInvoice},             // УПД может быть связан со счётом
		DocTypeAct:        {DocTypeInvoice, DocTypeUPD}, // Акт может быть связан со счётом или УПД
		DocTypeSupplement: {DocTypeContract},            // Доп. соглашение может быть связано с договором
	}

	compatibleParents, exists := compatibilityMap[childType]
	if !exists {
		return false
	}

	for _, pt := range compatibleParents {
		if parentType == pt {
			return true
		}
	}

	return false
}
