package platform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"bbs-aptcms/backend/internal/storage"
)

// Ошибки домена.
var (
	ErrAlreadyBootstrapped = errors.New("оператор платформы уже создан")
	ErrInvalidCredentials  = errors.New("неверный email или пароль")
	ErrOperatorDisabled    = errors.New("учётная запись оператора отключена")
	ErrEnterpriseNotFound  = errors.New("предприятие не найдено")
	ErrEmployeeNotFound    = errors.New("сотрудник не найден")
	ErrUserNotFound        = errors.New("учётная запись не найдена")
	ErrForbidden           = errors.New("недостаточно прав оператора")
	ErrInvalidDate         = errors.New("дата приёма указана в неверном формате")
	ErrPositionEmpty       = errors.New("необходимо выбрать или указать должность")
)

// ActorContext — сведения о вызывающем операторе.
type ActorContext struct {
	OperatorID string
	Role       string
	ClientIP   string
	UserAgent  string
}

// Service оркестрирует администрирование платформы.
type Service struct {
	repo   *Repository
	tokens *TokenService
	storage storage.Provider
}

// NewService создаёт Service.
func NewService(repo *Repository, tokens *TokenService) *Service {
	return &Service{repo: repo, tokens: tokens}
}

// SetStorage устанавливает провайдер хранения файлов.
func (s *Service) SetStorage(st storage.Provider) {
	s.storage = st
}

// ─────────────────────────────────────────────────────────────────────────
// Аутентификация
// ─────────────────────────────────────────────────────────────────────────

// BootstrapStatus сообщает, нужен ли первичный запуск.
func (s *Service) BootstrapStatus(ctx context.Context) (*BootstrapStatus, error) {
	n, err := s.repo.CountOperators(ctx)
	if err != nil {
		return nil, err
	}
	return &BootstrapStatus{NeedsSetup: n == 0}, nil
}

// Bootstrap создаёт первого оператора.
//
// Работает ТОЛЬКО пока таблица platform.operators пуста. Проверка стоит
// внутри транзакции, но между COUNT и INSERT остаётся окно: два
// одновременных запроса теоретически могут создать двух операторов.
// Для режима разработки это приемлемо; к продакшену механизм заменяется
// CLI-командой (см. README).
func (s *Service) Bootstrap(ctx context.Context, req BootstrapRequest, actor ActorContext) (*LoginResponse, error) {
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" || req.Password == "" {
		return nil, errors.New("укажите логин и пароль")
	}

	n, err := s.repo.CountOperators(ctx)
	if err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, ErrAlreadyBootstrapped
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("Bootstrap hash: %w", err)
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("Bootstrap begin tx: %w", err)
	}
	defer tx.Rollback()

	op := &Operator{
		Email:        req.Email,
		PasswordHash: string(hash),
		FullName:     strings.TrimSpace(req.FullName),
		Role:         RoleSuperadmin,
		IsActive:     true,
	}
	if err := s.repo.CreateOperator(ctx, tx, op); err != nil {
		return nil, fmt.Errorf("Bootstrap create: %w", err)
	}
	if err := s.repo.LogAction(ctx, tx, op.ID, ActionBootstrap, "operator", op.ID, "",
		map[string]any{"email": op.Email}, actor.ClientIP, actor.UserAgent); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("Bootstrap commit: %w", err)
	}

	token, err := s.tokens.Issue(op.ID, op.Role)
	if err != nil {
		return nil, err
	}
	return &LoginResponse{AccessToken: token, Operator: toView(op)}, nil
}

// Login выполняет вход оператора.
func (s *Service) Login(ctx context.Context, req LoginRequest, actor ActorContext) (*LoginResponse, error) {
	email := strings.TrimSpace(strings.ToLower(req.Email))
	op, err := s.repo.GetOperatorByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if op == nil {
		return nil, ErrInvalidCredentials
	}
	if !op.IsActive {
		return nil, ErrOperatorDisabled
	}
	if op.BlockedUntil != nil && op.BlockedUntil.After(time.Now()) {
		return nil, ErrOperatorDisabled
	}
	if err := bcrypt.CompareHashAndPassword([]byte(op.PasswordHash), []byte(req.Password)); err != nil {
		return nil, ErrInvalidCredentials
	}

	_ = s.repo.TouchLogin(ctx, op.ID)
	_ = s.repo.LogAction(ctx, nil, op.ID, ActionLogin, "operator", op.ID, "",
		nil, actor.ClientIP, actor.UserAgent)

	token, err := s.tokens.Issue(op.ID, op.Role)
	if err != nil {
		return nil, err
	}
	return &LoginResponse{AccessToken: token, Operator: toView(op)}, nil
}

// GetOperator возвращает текущего оператора.
func (s *Service) GetOperator(ctx context.Context, id string) (*OperatorView, error) {
	op, err := s.repo.GetOperatorByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if op == nil {
		return nil, ErrInvalidCredentials
	}
	return toView(op), nil
}

// ─────────────────────────────────────────────────────────────────────────
// Предприятия
// ─────────────────────────────────────────────────────────────────────────

// ListEnterprises возвращает реестр предприятий.
func (s *Service) ListEnterprises(ctx context.Context, search string) ([]EnterpriseListItem, error) {
	return s.repo.ListEnterprises(ctx, search)
}

// GetEnterprise возвращает сведения о предприятии.
func (s *Service) GetEnterprise(ctx context.Context, id string) (*EnterpriseDetails, error) {
	d, err := s.repo.GetEnterprise(ctx, id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, ErrEnterpriseNotFound
	}
	return d, nil
}

// UpdateEnterprise правит основные сведения.
func (s *Service) UpdateEnterprise(ctx context.Context, id string,
	req EnterpriseUpdateRequest, actor ActorContext) (*EnterpriseDetails, error) {

	if actor.Role == RoleReadonly {
		return nil, ErrForbidden
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("UpdateEnterprise begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.repo.UpdateEnterprise(ctx, tx, id, req); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrEnterpriseNotFound
		}
		return nil, err
	}
	if err := s.repo.LogAction(ctx, tx, actor.OperatorID, ActionEnterpriseUpdated,
		"enterprise", id, id, map[string]any{"name": req.Name},
		actor.ClientIP, actor.UserAgent); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("UpdateEnterprise commit: %w", err)
	}
	return s.GetEnterprise(ctx, id)
}

// PurgeEnterprise удаляет предприятие со всеми следами. Только superadmin.
func (s *Service) PurgeEnterprise(ctx context.Context, id string, actor ActorContext) (*DeleteReport, error) {
	if actor.Role != RoleSuperadmin {
		return nil, ErrForbidden
	}

	before, err := s.repo.GetEnterprise(ctx, id)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, ErrEnterpriseNotFound
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("PurgeEnterprise begin tx: %w", err)
	}
	defer tx.Rollback()

	// Журнал пишем до удаления — иначе не останется данных о том, что удалено.
	if err := s.repo.LogAction(ctx, tx, actor.OperatorID, ActionEnterpriseDeleted,
		"enterprise", id, id,
		map[string]any{
			"name":           before.Name,
			"inn":            before.INN,
			"user_count":     before.UserCount,
			"employee_count": before.EmployeeCount,
		}, actor.ClientIP, actor.UserAgent); err != nil {
		return nil, err
	}

	// Удаляем файлы из хранилища перед удалением записей из БД.
	if s.storage != nil {
		// All enterprise files live under the <enterprise_id>/ directory, so a single
		// recursive removal covers every category (billing, logo, department and KB
		// documents) including orphaned files not referenced by the database.
		if err := s.storage.DeleteDir(ctx, id); err != nil {
			// Cleaning up files must not cancel the deletion of the record itself,
			// but the failure is recorded for later manual inspection.
			_ = s.repo.LogAction(ctx, tx, actor.OperatorID, "enterprise_files_cleanup_error",
				"enterprise", id, id,
				map[string]any{"error": err.Error()}, actor.ClientIP, actor.UserAgent)
		}
	}

	report, err := s.repo.PurgeEnterprise(ctx, tx, id)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrEnterpriseNotFound
		}
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("PurgeEnterprise commit: %w", err)
	}
	return &DeleteReport{Deleted: report}, nil
}

// ─────────────────────────────────────────────────────────────────────────
// Сотрудники
// ─────────────────────────────────────────────────────────────────────────

// ListEmployees возвращает сотрудников предприятия.
func (s *Service) ListEmployees(ctx context.Context, enterpriseID string) ([]EmployeeItem, error) {
	return s.repo.ListEmployees(ctx, enterpriseID)
}

// ListDepartments возвращает подразделения предприятия.
func (s *Service) ListDepartments(ctx context.Context, enterpriseID string) ([]map[string]any, error) {
	return s.repo.ListDepartmentOptions(ctx, enterpriseID)
}

// ListUsers возвращает учётные записи предприятия.
func (s *Service) ListUsers(ctx context.Context, enterpriseID string) ([]UserItem, error) {
	return s.repo.ListUsers(ctx, enterpriseID)
}

// UpdateEmployee правит карточку сотрудника.
func (s *Service) UpdateEmployee(ctx context.Context, employeeID string,
	req EmployeeUpdateRequest, actor ActorContext) error {

	if actor.Role == RoleReadonly {
		return ErrForbidden
	}

	entID, err := s.repo.GetEmployeeEnterprise(ctx, employeeID)
	if err != nil {
		return err
	}
	if entID == "" {
		return ErrEmployeeNotFound
	}

	hireDate, err := time.Parse("2006-01-02", req.HireDate)
	if err != nil {
		return ErrInvalidDate
	}
	if req.PositionID == "" && strings.TrimSpace(req.PositionName) == "" {
		return ErrPositionEmpty
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("UpdateEmployee begin tx: %w", err)
	}
	defer tx.Rollback()

	positionID := req.PositionID
	if positionID == "" {
		positionID, err = s.repo.GetOrCreatePosition(ctx, tx, entID, strings.TrimSpace(req.PositionName))
		if err != nil {
			return err
		}
	}

	if err := s.repo.UpdateEmployee(ctx, tx, employeeID, req, positionID, hireDate); err != nil {
		if err == sql.ErrNoRows {
			return ErrEmployeeNotFound
		}
		return err
	}
	if err := s.repo.LogAction(ctx, tx, actor.OperatorID, ActionEmployeeUpdated,
		"employee", employeeID, entID, map[string]any{"full_name": req.FullName},
		actor.ClientIP, actor.UserAgent); err != nil {
		return err
	}
	return tx.Commit()
}

// PurgeEmployee удаляет сотрудника со всеми следами. Только superadmin.
func (s *Service) PurgeEmployee(ctx context.Context, employeeID string, actor ActorContext) (*DeleteReport, error) {
	if actor.Role != RoleSuperadmin {
		return nil, ErrForbidden
	}

	entID, err := s.repo.GetEmployeeEnterprise(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	if entID == "" {
		return nil, ErrEmployeeNotFound
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("PurgeEmployee begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.repo.LogAction(ctx, tx, actor.OperatorID, ActionEmployeeDeleted,
		"employee", employeeID, entID, nil, actor.ClientIP, actor.UserAgent); err != nil {
		return nil, err
	}

	report, err := s.repo.PurgeEmployee(ctx, tx, employeeID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrEmployeeNotFound
		}
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("PurgeEmployee commit: %w", err)
	}
	return &DeleteReport{Deleted: report}, nil
}

// PurgeUser удаляет учётную запись предприятия. Только superadmin.
func (s *Service) PurgeUser(ctx context.Context, userID string, actor ActorContext) error {
	if actor.Role != RoleSuperadmin {
		return ErrForbidden
	}

	entID, err := s.repo.GetUserEnterprise(ctx, userID)
	if err != nil {
		return err
	}
	if entID == "" {
		return ErrUserNotFound
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("PurgeUser begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.repo.PurgeUser(ctx, tx, userID); err != nil {
		if err == sql.ErrNoRows {
			return ErrUserNotFound
		}
		return err
	}
	if err := s.repo.LogAction(ctx, tx, actor.OperatorID, ActionUserDeleted,
		"user", userID, entID, nil, actor.ClientIP, actor.UserAgent); err != nil {
		return err
	}
	return tx.Commit()
}

// ResetUserPassword меняет пароль учётной записи предприятия.
func (s *Service) ResetUserPassword(ctx context.Context, userID, password string, actor ActorContext) error {
	if actor.Role == RoleReadonly {
		return ErrForbidden
	}
	if password == "" {
		return errors.New("пароль не может быть пустым")
	}

	entID, err := s.repo.GetUserEnterprise(ctx, userID)
	if err != nil {
		return err
	}
	if entID == "" {
		return ErrUserNotFound
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("ResetUserPassword hash: %w", err)
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("ResetUserPassword begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.repo.SetUserPassword(ctx, tx, userID, string(hash)); err != nil {
		if err == sql.ErrNoRows {
			return ErrUserNotFound
		}
		return err
	}
	// Сам пароль в журнал не попадает — только факт смены.
	if err := s.repo.LogAction(ctx, tx, actor.OperatorID, ActionUserPasswordReset,
		"user", userID, entID, nil, actor.ClientIP, actor.UserAgent); err != nil {
		return err
	}
	return tx.Commit()
}

func toView(o *Operator) *OperatorView {
	return &OperatorView{ID: o.ID, Email: o.Email, FullName: o.FullName, Role: o.Role}
}
