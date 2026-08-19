package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"golang.org/x/crypto/bcrypt"

	"bbs-aptcms/backend/internal/audit"
	"bbs-aptcms/backend/internal/draft"
	ent "bbs-aptcms/backend/internal/enterprise"
	hrpkg "bbs-aptcms/backend/internal/hr"
	"bbs-aptcms/backend/internal/notification"
	"bbs-aptcms/backend/internal/registry"
)

// EmailSender — канал доставки письма с кодом входа.
type EmailSender interface {
	Send(ctx context.Context, msg notification.EmailMessage) error
}

// Errors
var (
	ErrUserNotFound       = errors.New("пользователь не найден")
	ErrInvalidCredentials = errors.New("неверный email или пароль")
	ErrAccountLocked      = errors.New("учётная запись заблокирована")
	ErrEmailExists        = errors.New("пользователь с таким email уже существует")
	ErrINNAlreadyUsed     = errors.New("предприятие с таким ИНН уже зарегистрировано")
	ErrInvalidPassword    = errors.New("пароль должен быть не менее 6 символов и содержать буквы и цифры")
	ErrInvalidINN         = errors.New("ИНН должен быть 10 или 12 цифр с корректной контрольной суммой")
	ErrTrialTariffMissing = errors.New("пробный тариф не найден")
	ErrTokenExpired       = errors.New("токен истёк")

	ErrResendTooSoon = errors.New("повторите отправку кода через 60 секунд")
	ErrOTPRateLimit  = errors.New("слишком много запросов кода, повторите позже")
	ErrInvalidCode   = errors.New("неверный или истёкший код")
	ErrDraftNotFor   = errors.New("регистрация организации доступна только в режиме «Попробовать»")
	// ErrCurrentPasswordRequired — при смене существующего пароля нужен текущий.
	ErrCurrentPasswordRequired = errors.New("укажите текущий пароль")

	// ErrEmailNotConfirmed — аккаунт существует и пароль верный, но email не подтверждён.
	ErrEmailNotConfirmed = errors.New("подтвердите email — ссылка отправлена в письме")
	// ErrInvalidEmailToken — неверный/использованный/истёкший email-токен.
	ErrInvalidEmailToken = errors.New("неверная или недействительная ссылка")
)

// otpPurposeRegistration — назначение одноразового кода, подтверждающего
// парольную регистрацию (запись auth.otp_codes с email-ключом, миграция 000040).
const otpPurposeRegistration = "registration"

// Service оркестрирует аутентификацию и регистрацию.
type Service struct {
	authRepo     *Repository
	entRepo      *ent.Repository
	hrRepo       *hrpkg.Repository
	tokenService *TokenService
	email        EmailSender
	draftRepo    *draft.Repository
	registrySvc  *registry.Service
}

func NewService(authRepo *Repository, entRepo *ent.Repository, hrRepo *hrpkg.Repository,
	tokenService *TokenService, email EmailSender, draftRepo *draft.Repository, registrySvc *registry.Service) *Service {
	return &Service{
		authRepo:     authRepo,
		entRepo:      entRepo,
		hrRepo:       hrRepo,
		tokenService: tokenService,
		email:        email,
		draftRepo:    draftRepo,
		registrySvc:  registrySvc,
	}
}

// Validation

func ValidatePassword(pw string) error {
	if len(pw) < 6 {
		return ErrInvalidPassword
	}
	hasLetter, hasDigit := false, false
	for _, c := range pw {
		if unicode.IsLetter(c) {
			hasLetter = true
		}
		if c >= '0' && c <= '9' {
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return ErrInvalidPassword
	}
	return nil
}

var innRegex = regexp.MustCompile(`^\d{10}$|^\d{12}$`)

func ValidateINN(inn string) error {
	if !innRegex.MatchString(inn) {
		return ErrInvalidINN
	}
	if len(inn) == 10 {
		digits := make([]int, 10)
		for i, r := range inn {
			digits[i] = int(r - '0')
		}
		coeffs := []int{2, 4, 10, 3, 5, 9, 4, 6, 8}
		sum := 0
		for i := 0; i < 9; i++ {
			sum += digits[i] * coeffs[i]
		}
		check := (sum % 11) % 10
		if check != digits[9] {
			return ErrInvalidINN
		}
		return nil
	}
	digits := make([]int, 12)
	for i, r := range inn {
		digits[i] = int(r - '0')
	}
	coeffs11 := []int{7, 2, 4, 10, 3, 5, 9, 4, 6, 8}
	sum11 := 0
	for i := 0; i < 10; i++ {
		sum11 += digits[i] * coeffs11[i]
	}
	check11 := (sum11 % 11) % 10
	if check11 != digits[10] {
		return ErrInvalidINN
	}
	coeffs12 := []int{3, 7, 2, 4, 10, 3, 5, 9, 4, 6, 8}
	sum12 := 0
	for i := 0; i < 11; i++ {
		sum12 += digits[i] * coeffs12[i]
	}
	check12 := (sum12 % 11) % 10
	if check12 != digits[11] {
		return ErrInvalidINN
	}
	return nil
}

func (s *Service) CheckUserExists(ctx context.Context, email string) (bool, error) {
	return s.authRepo.CheckExists(ctx, email)
}

func (s *Service) Login(ctx context.Context, email, password string) (*LoginResponse, error) {
	user, err := s.authRepo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("Login: %w", err)
	}
	if user == nil {
		return nil, ErrInvalidCredentials
	}
	if user.BlockedUntil != nil && user.BlockedUntil.After(time.Now()) {
		return nil, ErrAccountLocked
	}
	// Аккаунт, вошедший по коду на email, пароля не имеет — вход по паролю к нему закрыт.
	if user.PasswordHash == "" {
		return nil, ErrInvalidCredentials
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		tx, txErr := s.authRepo.BeginTx(ctx)
		if txErr == nil {
			defer tx.Rollback()
			_ = s.authRepo.IncrementFailedAttempts(ctx, tx, user.ID)
			tx.Commit()
		}
		return nil, ErrInvalidCredentials
	}
	// Классический вход: до подтверждения email вход по паролю закрыт.
	if !user.EmailConfirmed {
		return nil, ErrEmailNotConfirmed
	}
	tx, err := s.authRepo.BeginTx(ctx)
	if err == nil {
		defer tx.Rollback()
		_ = s.authRepo.ResetFailedAttempts(ctx, tx, user.ID)
		tx.Commit()
	}
	entName, _ := s.authRepo.GetEnterpriseName(ctx, user.EnterpriseID)
	tokens, err := s.tokenService.IssuePair(user.ID, user.EnterpriseID, user.Role, user.Status)
	if err != nil {
		return nil, fmt.Errorf("Login issue tokens: %w", err)
	}
	return &LoginResponse{
		TokenResponse: *tokens,
		User: &View{
			ID:             user.ID,
			Email:          user.Email,
			Role:           user.Role,
			Status:         user.Status,
			EnterpriseID:   user.EnterpriseID,
			EnterpriseName: entName,
		},
	}, nil
}

type RegisterDTO struct {
	Email          string
	Password       string
	AdminFullName  string
	AdminPhone     string
	EnterpriseName string
	INN            string
	OGRN           string
	LegalAddress   string
	ActualAddress  string
	Industry       string
	ContactPhone   string
	ContactEmail   string

	BIK                  string
	BankName             string
	CorrespondentAccount string
	CheckingAccount      string
	RecipientINN         string
	RecipientName        string
	KPP                  string

	TariffID     string
	PeriodMonths int
	AutoRenew    bool

	ClientIP  string
	UserAgent string
}

func (s *Service) Register(ctx context.Context, dto RegisterDTO) (*RegisterResponse, error) {
	// if err := ValidatePassword(dto.Password); err != nil {
	// 	return nil, err
	// }
	// if err := ValidateINN(dto.INN); err != nil {
	// 	return nil, err
	// }
	existing, err := s.entRepo.GetByINN(ctx, dto.INN)
	if err != nil {
		return nil, fmt.Errorf("Register check INN: %w", err)
	}
	if existing != nil {
		return nil, ErrINNAlreadyUsed
	}
	exists, err := s.authRepo.CheckExists(ctx, dto.Email)
	if err != nil {
		return nil, fmt.Errorf("Register check email: %w", err)
	}
	if exists {
		return nil, ErrEmailExists
	}
	trial, err := s.entRepo.GetTrialTariff(ctx)
	if err != nil {
		return nil, fmt.Errorf("Register get trial: %w", err)
	}
	if trial == nil {
		return nil, ErrTrialTariffMissing
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(dto.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("Register hash password: %w", err)
	}

	tx, err := s.authRepo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("Register begin tx: %w", err)
	}
	defer tx.Rollback()

	now := time.Now().UTC()
	subEnds := now.AddDate(0, trial.PeriodMonths, 0)

	enterprise := &ent.Enterprise{
		Name:             dto.EnterpriseName,
		INN:              dto.INN,
		OGRN:             dto.OGRN,
		LegalAddress:     dto.LegalAddress,
		ActualAddress:    dto.ActualAddress,
		Industry:         dto.Industry,
		ContactPhone:     dto.ContactPhone,
		ContactEmail:     dto.ContactEmail,
		Timezone:         "UTC",
		Language:         "ru",
		RegistrationDate: now,
		AutoRenew:        dto.AutoRenew,
	}
	if err := s.entRepo.Create(ctx, tx, enterprise); err != nil {
		return nil, fmt.Errorf("Register create enterprise: %w", err)
	}

	if dto.BIK != "" && dto.CheckingAccount != "" {
		bd := &ent.BankDetails{
			EnterpriseID:         enterprise.ID,
			BankName:             dto.BankName,
			BIK:                  dto.BIK,
			CorrespondentAccount: dto.CorrespondentAccount,
			CheckingAccount:      dto.CheckingAccount,
			RecipientName:        dto.RecipientName,
			RecipientINN:         dto.RecipientINN,
			RecipientKPP:         dto.KPP,
			IsCurrent:            true,
		}
		if err := s.entRepo.CreateBankDetails(ctx, tx, bd); err != nil {
			return nil, fmt.Errorf("Register create bank details: %w", err)
		}
	}

	sub := &ent.Subscription{
		EnterpriseID: enterprise.ID,
		TariffID:     trial.ID,
		StartedAt:    now,
		EndsAt:       subEnds,
		AutoRenew:    false,
	}
	if err := s.entRepo.CreateSubscription(ctx, tx, sub); err != nil {
		return nil, fmt.Errorf("Register create subscription: %w", err)
	}

	position, err := s.hrRepo.GetOrCreatePosition(ctx, tx, enterprise.ID, "Администратор предприятия")
	if err != nil {
		return nil, fmt.Errorf("Register create position: %w", err)
	}

	department := &hrpkg.Department{
		EnterpriseID: enterprise.ID,
		ParentID:     nil,
		Name:         "Головное подразделение",
		Code:         "ROOT",
		DeptType:     hrpkg.DepartmentTypeDepartment,
	}
	if err := s.hrRepo.CreateDepartment(ctx, tx, department); err != nil {
		return nil, fmt.Errorf("Register create department: %w", err)
	}
	tabNumber := fmt.Sprintf("EMP-%s", enterprise.ID[:8])
	employee := &hrpkg.Employee{
		EnterpriseID: enterprise.ID,
		DepartmentID: department.ID,
		PositionID:   position.ID,
		FullName:     dto.AdminFullName,
		TabNumber:    tabNumber,
		Phone:        dto.AdminPhone,
		Email:        dto.Email,
		HireDate:     now,
		Status:       "active",
	}
	if err := s.hrRepo.CreateEmployee(ctx, tx, employee); err != nil {
		return nil, fmt.Errorf("Register create employee: %w", err)
	}

	user := &User{
		EnterpriseID: enterprise.ID,
		Email:        dto.Email,
		PasswordHash: string(passwordHash),
		Role:         RoleEnterpriseAdmin,
		Status:       UserStatusActive,
		// Предприятие создаётся уже аутентифицированным оператором (или из карточки
		// входа нового пользователя). Аккаунт подтверждён сразу.
		EmailConfirmed: true,
		TwoFAEnabled: false,
		DepartmentID: &department.ID,
	}
	if err := s.authRepo.CreateUser(ctx, tx, user); err != nil {
		return nil, fmt.Errorf("Register create user: %w", err)
	}

	auditEntry := &audit.AuditLogEntry{
		EnterpriseID: enterprise.ID,
		ActorUserID:  &user.ID,
		ActorRole:    &user.Role,
		Action:       "enterprise_registered",
		EntityType:   "enterprise",
		EntityID:     &enterprise.ID,
		Details: map[string]any{
			"user_id":   user.ID,
			"user_role": user.Role,
		},
		IPAddress: dto.ClientIP,
		UserAgent: dto.UserAgent,
	}
	if err := audit.LogAudit(ctx, tx, auditEntry); err != nil {
		return nil, fmt.Errorf("Register log audit: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("Register commit: %w", err)
	}

	tokens, err := s.tokenService.IssuePair(user.ID, enterprise.ID, user.Role, user.Status)
	if err != nil {
		return nil, fmt.Errorf("Register issue tokens: %w", err)
	}
	return &RegisterResponse{
		TokenResponse: *tokens,
		User: &View{
			ID:             user.ID,
			Email:          user.Email,
			Role:           user.Role,
			Status:         user.Status,
			EnterpriseID:   user.EnterpriseID,
			EnterpriseName: enterprise.Name,
		},
		Enterprise: &enterpriseView{
			ID:   enterprise.ID,
			Name: enterprise.Name,
			INN:  enterprise.INN,
		},
	}, nil
}

func (s *Service) Refresh(ctx context.Context, refreshTokenStr string) (*TokenResponse, error) {
	claims, err := s.tokenService.Verify(refreshTokenStr)
	if err != nil {
		return nil, fmt.Errorf("Refresh verify: %w", err)
	}
	if claims.TokenType != "refresh" {
		return nil, errors.New("неверный тип токена")
	}
	user, err := s.authRepo.GetUserByID(ctx, claims.UserID)
	if err != nil {
		return nil, fmt.Errorf("Refresh get user: %w", err)
	}
	if user == nil {
		return nil, ErrUserNotFound
	}
	if user.Status == UserStatusBlocked {
		return nil, ErrAccountLocked
	}
	tokens, err := s.tokenService.IssuePair(user.ID, user.EnterpriseID, user.Role, user.Status)
	if err != nil {
		return nil, fmt.Errorf("Refresh issue tokens: %w", err)
	}
	return tokens, nil
}

func (s *Service) GetUser(ctx context.Context, userID string) (*View, error) {
	user, err := s.authRepo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("GetUser: %w", err)
	}
	if user == nil {
		return nil, ErrUserNotFound
	}
	entName, _ := s.authRepo.GetEnterpriseName(ctx, user.EnterpriseID)
	return &View{
		ID:             user.ID,
		Email:          user.Email,
		Role:           user.Role,
		Status:         user.Status,
		EnterpriseID:   user.EnterpriseID,
		EnterpriseName: entName,
	}, nil
}

// SetPassword задаёт пароль для штатного входа.
//   - если у пользователя ещё нет пароля (вошёл по коду) — просто задаёт;
//   - если пароль уже есть — требует текущий пароль (currentPassword).
func (s *Service) SetPassword(ctx context.Context, userID, newPassword, currentPassword string) error {
	if err := ValidatePassword(newPassword); err != nil {
		return err
	}

	user, err := s.authRepo.GetUserByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("SetPassword get user: %w", err)
	}
	if user == nil {
		return ErrUserNotFound
	}

	if user.PasswordHash != "" {
		if currentPassword == "" {
			return ErrCurrentPasswordRequired
		}
		if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(currentPassword)); err != nil {
			return ErrInvalidCredentials
		}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("SetPassword hash: %w", err)
	}
	if err := s.authRepo.UpdatePassword(ctx, userID, string(hash)); err != nil {
		return err
	}
	return nil
}

// RegisterDemo — классическая регистрация нового пользователя по паролю,
// подтверждаемая одноразовым кодом из письма (назначение 'registration').
// Создаёт draft-аккаунт (без предприятия, sandbox-тенант) с заданным паролем
// и выписывает токены входа: draft-пользователь попадает в режим «Попробовать»
// и сможет создавать организацию (выбор режима после входа — без изменений).
func (s *Service) RegisterDemo(ctx context.Context, email, password, code, ip, ua string) (*LoginResponse, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	code = strings.TrimSpace(code)
	if err := ValidatePassword(password); err != nil {
		return nil, err
	}

	existing, err := s.authRepo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("RegisterDemo get user: %w", err)
	}
	if existing != nil {
		return nil, ErrEmailExists
	}

	// Одноразовый код подтверждения регистрации (по email).
	otp, err := s.authRepo.GetActiveOTPByEmail(ctx, email, otpPurposeRegistration)
	if err != nil {
		return nil, err
	}
	if otp == nil || otp.CodeHash != hashCode(code) {
		return nil, ErrInvalidCode
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("RegisterDemo hash: %w", err)
	}

	u := &User{
		EnterpriseID:   sandboxEnterpriseID,
		Email:          email,
		PasswordHash:   string(hash),
		Role:           RoleEnterpriseAdmin,
		Status:         UserStatusDraft,
		EmailConfirmed: true, // подтверждено кодом регистрации
	}

	tx, err := s.authRepo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("RegisterDemo begin tx: %w", err)
	}
	defer tx.Rollback()
	if err := s.authRepo.CreateUser(ctx, tx, u); err != nil {
		return nil, fmt.Errorf("RegisterDemo create user: %w", err)
	}
	if err := s.authRepo.MarkOTPUsed(ctx, tx, otp.ID); err != nil {
		return nil, fmt.Errorf("RegisterDemo mark otp used: %w", err)
	}
	if err := audit.LogAudit(ctx, tx, &audit.AuditLogEntry{
		EnterpriseID: sandboxEnterpriseID, ActorUserID: &u.ID, ActorRole: &u.Role,
		Action: "draft_created", EntityType: "user", EntityID: &u.ID,
		Details:   map[string]any{"email": email, "mode": "registration_code"},
		IPAddress: ip, UserAgent: ua,
	}); err != nil {
		return nil, fmt.Errorf("RegisterDemo audit: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("RegisterDemo commit: %w", err)
	}

	tokens, err := s.tokenService.IssuePair(u.ID, sandboxEnterpriseID, u.Role, u.Status)
	if err != nil {
		return nil, fmt.Errorf("RegisterDemo issue tokens: %w", err)
	}
	entName, _ := s.authRepo.GetEnterpriseName(ctx, sandboxEnterpriseID)
	return &LoginResponse{
		TokenResponse: *tokens,
		User: &View{
			ID:             u.ID,
			Email:          u.Email,
			Role:           u.Role,
			Status:         u.Status,
			EnterpriseID:   u.EnterpriseID,
			EnterpriseName: entName,
		},
	}, nil
}

// SendRegistrationCode отправляет одноразовый код подтверждения регистрации на
// email (кнопка «Выслать» в форме регистрации). Аккаунта ещё нет.
func (s *Service) SendRegistrationCode(ctx context.Context, email, ip, ua string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return ErrInvalidCredentials
	}
	exists, err := s.authRepo.CheckExists(ctx, email)
	if err != nil {
		return fmt.Errorf("SendRegistrationCode check user: %w", err)
	}
	if exists {
		return ErrEmailExists
	}

	// Rate-limit: не более 5 кодов в час, повтор не чаще 1 раза в 60 сек.
	if n, err := s.authRepo.CountRecentOTPSentByEmail(ctx, email, otpPurposeRegistration); err != nil {
		return err
	} else if n >= 5 {
		return ErrOTPRateLimit
	}
	if last, err := s.authRepo.LastOTPSentAtByEmail(ctx, email, otpPurposeRegistration); err != nil {
		return err
	} else if last != nil && time.Since(*last) < time.Minute {
		return ErrResendTooSoon
	}

	code, err := generateLoginCode()
	if err != nil {
		return fmt.Errorf("SendRegistrationCode generate: %w", err)
	}

	tx, err := s.authRepo.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("SendRegistrationCode begin tx: %w", err)
	}
	defer tx.Rollback()
	o := &OTPCode{
		Email:     email,
		CodeHash:  hashCode(code),
		Purpose:   otpPurposeRegistration,
		Channel:   "email",
		ExpiresAt: time.Now().UTC().Add(5 * time.Minute),
	}
	if err := s.authRepo.CreateOTPByEmail(ctx, tx, o); err != nil {
		return fmt.Errorf("SendRegistrationCode create otp: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("SendRegistrationCode commit: %w", err)
	}

	if s.email != nil {
		_ = s.email.Send(ctx, notification.EmailMessage{
			To:      email,
			Subject: "Код подтверждения регистрации в АСУОП",
			Body:    "Ваш код подтверждения регистрации: " + code + "\n\nКод действителен 5 минут.",
		})
	}
	return nil
}

// ─────────────────────────────────────────────────────────────────────────
// Подтверждение email и сброс пароля (классический вход)
// ─────────────────────────────────────────────────────────────────────────

// hashToken возвращает SHA-256 хеш из строки (храним только хеш токена).
func hashToken(plain string) string {
	h := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(h[:])
}

// hashCode — SHA-256 хеш одноразового кода (для auth.otp_codes.code_hash).
func hashCode(code string) string {
	return hashToken(code)
}

// generateLoginCode генерирует 6-значный одноразовый код (crypto/rand).
func generateLoginCode() (string, error) {
	b := make([]byte, 3)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	n := int(b[0])<<16 | int(b[1])<<8 | int(b[2])
	return fmt.Sprintf("%06d", n%1000000), nil
}

// newEmailToken генерирует криптостойкий одноразовый токен и сохраняет его хеш.
func newEmailToken() (plain string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// publicLink строит ссылку на фронтенд (baseURL + path + query-токен).
func publicLink(baseURL, path, token string) string {
	return strings.TrimRight(baseURL, "/") + path + url.QueryEscape(token)
}

// sendPasswordResetEmail создаёт токен сброса и отправляет письмо со ссылкой.
// baseURL — публичный адрес из входящего запроса (см. requestPublicBaseURL).
func (s *Service) sendPasswordResetEmail(ctx context.Context, userID, email, baseURL string) error {
	plain, err := newEmailToken()
	if err != nil {
		return fmt.Errorf("sendPasswordResetEmail gen: %w", err)
	}
	tx, err := s.authRepo.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	tok := &EmailToken{
		UserID:    userID,
		TokenHash: hashToken(plain),
		Purpose:   EmailTokenPurposePasswordReset,
		ExpiresAt: time.Now().UTC().Add(1 * time.Hour),
	}
	if err := s.authRepo.CreateEmailToken(ctx, tx, tok); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	link := publicLink(baseURL, "/sketch/reset-password?token=", plain)
	if s.email != nil {
		return s.email.Send(ctx, notification.EmailMessage{
			To:      email,
			Subject: "Сброс пароля в АСУОП",
			Body:    "Для сброса пароля перейдите по ссылке:\n" + link + "\n\nСсылка действительна 1 час и используется один раз.",
		})
	}
	return nil
}

// findTokenByHash возвращает активный email-токен по хешу и цели.
func (s *Service) findTokenByHash(ctx context.Context, hash, purpose string) (*EmailToken, error) {
	// Ищем по всем пользователям (хеш уникален), отсекая использованные/истёкшие.
	query := `SELECT id, user_id, token_hash, purpose::text, used, expires_at, created_at
	          FROM auth.email_tokens
	          WHERE token_hash = $1 AND purpose = $2::auth.email_token_purpose
	            AND used = FALSE AND expires_at > NOW()
	          ORDER BY created_at DESC LIMIT 1`
	row := s.authRepo.Pool().QueryRowContext(ctx, query, hash, purpose)
	var t EmailToken
	if err := row.Scan(&t.ID, &t.UserID, &t.TokenHash, &t.Purpose, &t.Used, &t.ExpiresAt, &t.CreatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("findTokenByHash: %w", err)
	}
	return &t, nil
}

// RequestPasswordReset отправляет письмо со ссылкой сброса пароля. Для
// неизвестного email — «условный успех» (не раскрываем наличие аккаунта).
// baseURL — публичный адрес из входящего запроса (см. requestPublicBaseURL).
func (s *Service) RequestPasswordReset(ctx context.Context, email, ip, ua, baseURL string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	user, err := s.authRepo.GetUserByEmail(ctx, email)
	if err != nil {
		return fmt.Errorf("RequestPasswordReset get user: %w", err)
	}
	if user == nil || user.Status == UserStatusBlocked {
		return nil
	}
	if err := s.sendPasswordResetEmail(ctx, user.ID, user.Email, baseURL); err != nil {
		return err
	}
	return nil
}

// ResetPassword меняет пароль по одноразовому токену сброса.
func (s *Service) ResetPassword(ctx context.Context, rawToken, newPassword, ip, ua string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return ErrInvalidEmailToken
	}
	if err := ValidatePassword(newPassword); err != nil {
		return err
	}
	hash := hashToken(rawToken)

	tok, err := s.findTokenByHash(ctx, hash, EmailTokenPurposePasswordReset)
	if err != nil {
		return err
	}
	if tok == nil {
		return ErrInvalidEmailToken
	}

	user, err := s.authRepo.GetUserByID(ctx, tok.UserID)
	if err != nil {
		return fmt.Errorf("ResetPassword get user: %w", err)
	}
	if user == nil || user.Status == UserStatusBlocked {
		return ErrInvalidEmailToken
	}

	passHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("ResetPassword hash: %w", err)
	}

	tx, err := s.authRepo.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.authRepo.UpdatePasswordTx(ctx, tx, user.ID, string(passHash)); err != nil {
		return fmt.Errorf("ResetPassword update: %w", err)
	}
	if err := s.authRepo.MarkEmailTokenUsed(ctx, tx, tok.ID); err != nil {
		return err
	}
	if err := audit.LogAudit(ctx, tx, &audit.AuditLogEntry{
		EnterpriseID: user.EnterpriseID, ActorUserID: &user.ID, ActorRole: &user.Role,
		Action: "password_reset", EntityType: "user", EntityID: &user.ID,
		Details: map[string]any{"method": "link"}, IPAddress: ip, UserAgent: ua,
	}); err != nil {
		return fmt.Errorf("ResetPassword audit: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	// Анулируем оставшиеся ссылки сброса.
	_ = s.authRepo.InvalidateEmailTokens(ctx, user.ID, EmailTokenPurposePasswordReset)
	return nil
}

// audit — вспомогательная запись в журнал без транзакции (мягкая).
func (s *Service) audit(ctx context.Context, user *User, action, entityType string, details map[string]any, ip, ua string) error {
	if user == nil {
		return nil
	}
	tx, err := s.authRepo.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	entry := &audit.AuditLogEntry{
		EnterpriseID: user.EnterpriseID, ActorUserID: &user.ID, ActorRole: &user.Role,
		Action: action, EntityType: entityType, EntityID: &user.ID,
		Details: details, IPAddress: ip, UserAgent: ua,
	}
	if err := audit.LogAudit(ctx, tx, entry); err != nil {
		return err
	}
	return tx.Commit()
}

// ─────────────────────────────────────────────────────────────────────────
// Привязка «Черновик → Пробный» (полная регистрация предприятия)
// ─────────────────────────────────────────────────────────────────────────

// CompleteRegistration создаёт настоящее предприятие для draft-пользователя,
// проходит ЕГРЮЛ-проверку ИНН, материализует черновик и переводит статус
// пользователя в active. Единственная точка, где «регистрируется предприятие».
func (s *Service) CompleteRegistration(ctx context.Context, userID string, req CompleteRegistrationRequest, ip, ua string) (*RegisterResponse, error) {
	user, err := s.authRepo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("CompleteRegistration get user: %w", err)
	}
	if user == nil {
		return nil, ErrUserNotFound
	}
	if user.Status != UserStatusDraft {
		return nil, ErrDraftNotFor
	}

	log.Printf("CompleteRegistration: begin user=%s email=%s inn=%s entName=%q",
		userID, user.Email, req.INN, req.EnterpriseName)

	if err := ValidateINN(req.INN); err != nil {
		return nil, err
	}
	// Дубль ИНН отклоняется до обращения во внешний сервис.
	existing, err := s.entRepo.GetByINN(ctx, req.INN)
	if err != nil {
		return nil, fmt.Errorf("CompleteRegistration check INN: %w", err)
	}
	if existing != nil {
		return nil, ErrINNAlreadyUsed
	}

	// ЕГРЮЛ-проверка (п. 4.2.12): обязательна перед созданием «Пробного».
	// Если проверка не настроена — пропускаем (как и на фронте в форме), иначе
	// не смог бы пройти draft-пользователь в локальной разработке без dadata.
	if s.registrySvc != nil && s.registrySvc.Enabled(ctx) {
		if _, err := s.registrySvc.LookupParty(ctx, req.INN, ip); err != nil {
			return nil, fmt.Errorf("ИНН не подтверждён: %w", err)
		}
	}

	trial, err := s.entRepo.GetTrialTariff(ctx)
	if err != nil {
		return nil, fmt.Errorf("CompleteRegistration get trial: %w", err)
	}
	if trial == nil {
		return nil, ErrTrialTariffMissing
	}

	// Черновик читаем до начала транзакции (материализация внутри tx).
	ws, err := s.draftRepo.GetWorkspace(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("CompleteRegistration get workspace: %w", err)
	}

	tx, err := s.authRepo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("CompleteRegistration begin tx: %w", err)
	}
	defer tx.Rollback()

	now := time.Now().UTC()
	enterprise := &ent.Enterprise{
		Name:             req.EnterpriseName,
		INN:              req.INN,
		OGRN:             req.OGRN,
		LegalAddress:     req.LegalAddress,
		ActualAddress:    req.ActualAddress,
		Industry:         req.Industry,
		ContactPhone:     req.ContactPhone,
		ContactEmail:     req.ContactEmail,
		Timezone:         "UTC",
		Language:         "ru",
		RegistrationDate: now,
		TrialEndsAt:      ptrTime(now.AddDate(0, trial.PeriodMonths, 0)),
	}
	if err := s.entRepo.Create(ctx, tx, enterprise); err != nil {
		return nil, fmt.Errorf("CompleteRegistration create enterprise: %w", err)
	}
	log.Printf("CompleteRegistration: enterprise created id=%s", enterprise.ID)

	sub := &ent.Subscription{
		EnterpriseID: enterprise.ID,
		TariffID:     trial.ID,
		StartedAt:    now,
		EndsAt:       now.AddDate(0, trial.PeriodMonths, 0),
	}
	if err := s.entRepo.CreateSubscription(ctx, tx, sub); err != nil {
		return nil, fmt.Errorf("CompleteRegistration create subscription: %w", err)
	}

	position, err := s.hrRepo.GetOrCreatePosition(ctx, tx, enterprise.ID, "Администратор предприятия")
	if err != nil {
		return nil, fmt.Errorf("CompleteRegistration create admin position: %w", err)
	}
	rootDept := &hrpkg.Department{
		EnterpriseID: enterprise.ID,
		ParentID:     nil,
		Name:         "Головное подразделение",
		Code:         "ROOT",
		DeptType:     hrpkg.DepartmentTypeDepartment,
	}
	if err := s.hrRepo.CreateDepartment(ctx, tx, rootDept); err != nil {
		return nil, fmt.Errorf("CompleteRegistration create root department: %w", err)
	}
	log.Printf("CompleteRegistration: root department id=%s", rootDept.ID)

	fullName := strings.TrimSpace(req.AdminFullName)
	if fullName == "" {
		fullName = "Администратор"
	}
	phone := req.ContactPhone
	if phone == "" {
		phone = "0000000000"
	}
	adminEmp := &hrpkg.Employee{
		EnterpriseID: enterprise.ID,
		DepartmentID: rootDept.ID,
		PositionID:   position.ID,
		FullName:     fullName,
		TabNumber:    fmt.Sprintf("EMP-%s", enterprise.ID[:8]),
		Phone:        phone,
		Email:        req.ContactEmail,
		HireDate:     now,
		Status:       "active",
	}
	if err := s.hrRepo.CreateEmployee(ctx, tx, adminEmp); err != nil {
		log.Printf("CompleteRegistration: create admin employee FAILED: %v", err)
		return nil, fmt.Errorf("CompleteRegistration create admin employee: %w", err)
	}
	log.Printf("CompleteRegistration: admin employee id=%s", adminEmp.ID)

	// Перевод пользователя в реальный тенант, статус → active.
	// ВАЖНО: материализация черновика вынесена из этой транзакции — одна ошибка
	// импорта не должна прерывать создание организации (SQLSTATE 25P02).
	if err := s.authRepo.AttachUserToEnterprise(ctx, tx, userID, enterprise.ID, RoleEnterpriseAdmin, &rootDept.ID); err != nil {
		log.Printf("CompleteRegistration: attach user FAILED (возможен сбой предыдущего оператора в tx): %v", err)
		return nil, fmt.Errorf("CompleteRegistration attach user: %w", err)
	}
	if err := s.draftRepo.DeleteWorkspaceTx(ctx, tx, userID); err != nil {
		return nil, fmt.Errorf("CompleteRegistration delete workspace: %w", err)
	}

	if err := audit.LogAudit(ctx, tx, &audit.AuditLogEntry{
		EnterpriseID: enterprise.ID, ActorUserID: &userID, ActorRole: &user.Role,
		Action: "enterprise_registered", EntityType: "enterprise", EntityID: &enterprise.ID,
		Details:   map[string]any{"user_id": userID, "user_role": RoleEnterpriseAdmin, "from": "draft"},
		IPAddress: ip, UserAgent: ua,
	}); err != nil {
		return nil, fmt.Errorf("CompleteRegistration audit: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("CompleteRegistration commit: %w", err)
	}

	// Материализация черновика — в ОТДЕЛЬНОЙ транзакции, best-effort. Если часть
	// строк не перенеслась, организация уже создана; ошибка только логируется.
	if merr := s.materializeDraft(ctx, enterprise.ID, rootDept.ID, ws); merr != nil {
		log.Printf("CompleteRegistration: материализация черновика %s не выполнена полностью: %v", userID, merr)
	}

	tokens, err := s.tokenService.IssuePair(userID, enterprise.ID, RoleEnterpriseAdmin, UserStatusActive)
	if err != nil {
		return nil, fmt.Errorf("CompleteRegistration issue tokens: %w", err)
	}
	return &RegisterResponse{
		TokenResponse: *tokens,
		User: &View{
			ID:             userID,
			Email:          user.Email,
			Role:           RoleEnterpriseAdmin,
			Status:         UserStatusActive,
			EnterpriseID:   enterprise.ID,
			EnterpriseName: enterprise.Name,
		},
		Enterprise: &enterpriseView{
			ID:   enterprise.ID,
			Name: enterprise.Name,
			INN:  enterprise.INN,
		},
	}, nil
}

func ptrTime(t time.Time) *time.Time { return &t }

// materializeDraft переносит черновик (подразделения и сотрудники) из JSONB в
// domain-таблицы нового предприятия. Вызывается В ОТДЕЛЬНОЙ транзакции после
// создания организации (best-effort): ошибка импорта не должна отменять
// регистрацию. Инструкции, тесты и файлы переносятся в отдельных шагах.
func (s *Service) materializeDraft(ctx context.Context, entID, rootID string, ws *draft.Workspace) error {
	if ws == nil || len(ws.Data) == 0 {
		return nil
	}
	payload, err := draft.ParsePayload(ws.Data)
	if err != nil {
		return nil
	}

	tx, err := s.hrRepo.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Карта ключ черновика → реальный id подразделения.
	deptMap := map[string]string{}
	// Уникальность имени среди соседей (uq_department_name_parent).
	usedDeptNames := map[string]map[string]bool{}

	build := func(parentOnly bool) error {
		for _, d := range payload.Departments {
			if _, done := deptMap[d.Key]; done {
				continue
			}
			isTop := d.ParentKey == ""
			if parentOnly && !isTop {
				continue
			}
			if d.Name == "" {
				continue
			}
			parentID := rootID
			if !isTop {
				pid, ok := deptMap[d.ParentKey]
				if !ok {
					continue // родителя ещё нет — следующий проход
				}
				parentID = pid
			}
			if usedDeptNames[parentID] == nil {
				usedDeptNames[parentID] = map[string]bool{}
			}
			name, base := d.Name, d.Name
			for n := 1; usedDeptNames[parentID][name]; n++ {
				name = fmt.Sprintf("%s (%d)", base, n)
			}
			dept := &hrpkg.Department{
				EnterpriseID: entID,
				ParentID:     &parentID,
				Name:         name,
				Code:         d.Code,
				DeptType:     normalizeDeptType(d.Type),
			}
			if err := s.hrRepo.CreateDepartment(ctx, tx, dept); err != nil {
				return fmt.Errorf("создание подразделения %q: %w", name, err)
			}
			usedDeptNames[parentID][name] = true
			deptMap[d.Key] = dept.ID
		}
		return nil
	}
	if err := build(true); err != nil {
		return err
	}
	if err := build(false); err != nil {
		return err
	}

	// Уникальность табельного номера (uq_employee_tab_number) и телефона
	// (uq_employee_phone) в пределах нового предприятия.
	usedTab, usedPhone := map[string]bool{}, map[string]bool{}
	for i, e := range payload.Employees {
		if e.FullName == "" {
			continue
		}
		deptID := deptMap[e.DepartmentKey]
		if deptID == "" {
			deptID = rootID
		}
		posName := e.PositionName
		if posName == "" {
			posName = "Сотрудник"
		}
		pos, err := s.hrRepo.GetOrCreatePosition(ctx, tx, entID, posName)
		if err != nil {
			return err
		}
		hireDate := time.Now().UTC()
		if d, perr := hrpkg.ParseHireDate(e.HireDate); perr == nil {
			hireDate = d
		}
		tab := e.TabNumber
		if tab == "" || usedTab[tab] {
			tab = fmt.Sprintf("T-%s-%d", entID[:8], i+1)
		}
		for usedTab[tab] {
			tab = fmt.Sprintf("T-%s-%d-%d", entID[:8], i+1, i+2)
		}
		phone := e.Phone
		if phone == "" || usedPhone[phone] {
			phone = fmt.Sprintf("7%011d", 10000000000+i+1)
		}
		for usedPhone[phone] {
			phone = fmt.Sprintf("7%011d", 10000000000+i+2)
		}
		if err := s.hrRepo.CreateEmployee(ctx, tx, &hrpkg.Employee{
			EnterpriseID: entID,
			DepartmentID: deptID,
			PositionID:   pos.ID,
			FullName:     e.FullName,
			TabNumber:    tab,
			Phone:        phone,
			Email:        e.Email,
			HireDate:     hireDate,
			Status:       "active",
		}); err != nil {
			return fmt.Errorf("создание сотрудника %q: %w", e.FullName, err)
		}
		usedTab[tab] = true
		usedPhone[phone] = true
	}
	return tx.Commit()
}

// normalizeDeptType приводит тип подразделения из черновика к hr.department_type.
func normalizeDeptType(t string) string {
	switch t {
	case hrpkg.DepartmentTypeSection, hrpkg.DepartmentTypeBrigade,
		hrpkg.DepartmentTypeDepartment, hrpkg.DepartmentTypeSector,
		hrpkg.DepartmentTypeWorkshop:
		return t
	default:
		return hrpkg.DepartmentTypeDepartment
	}
}
