package hr

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"bbs-aptcms/backend/internal/audit"
	"bbs-aptcms/backend/internal/storage"
)

// Ошибки домена.
var (
	ErrNotFound         = errors.New("сотрудник не найден")
	ErrTabNumberTaken   = errors.New("табельный номер уже занят другим сотрудником")
	ErrPhoneTaken       = errors.New("этот телефон уже указан у другого сотрудника")
	ErrEmailTaken       = errors.New("этот email уже указан у другого сотрудника")
	ErrDepartmentScope  = errors.New("подразделение недоступно")
	ErrPositionUnknown  = errors.New("должность не найдена")
	ErrPositionEmpty    = errors.New("необходимо выбрать или указать должность")
	ErrInvalidDate      = errors.New("дата приёма указана в неверном формате")
	ErrFutureDate       = errors.New("дата приёма не может быть в будущем")
	ErrInvalidPhone     = errors.New("телефон указан в неверном формате")
	ErrInvalidEmail     = errors.New("email указан в неверном формате")
	ErrInvalidStatus    = errors.New("недопустимый статус")
	ErrAlreadyDismissed = errors.New("уволенного сотрудника нельзя вернуть: увольнение необратимо (п. 4.2.3)")

	// Оргструктура (п. 4.2.2)
	ErrDeptNotFound   = errors.New("подразделение не найдено")
	ErrDeptNameTaken  = errors.New("подразделение с таким названием уже есть на этом уровне")
	ErrDeptType       = errors.New("недопустимый тип подразделения")
	ErrDeptDepth      = fmt.Errorf("превышена максимальная глубина вложенности: %d уровней", MaxDepartmentDepth)
	ErrDeptCycle      = errors.New("нельзя перенести подразделение внутрь его собственного поддерева")
	ErrDeptHasStaff   = errors.New("в подразделении есть сотрудники — сначала переведите или удалите их")
	ErrDeptHasChild   = errors.New("у подразделения есть вложенные — сначала удалите или перенесите их")
	ErrDeptSameParent = errors.New("подразделение уже находится в этом месте дерева")

	// Документы подразделения (п. 4.2.2)
	ErrDeptDocNotFound = errors.New("документ не найден")
	ErrDeptDocType     = errors.New("допустимые форматы: PDF, PNG, JPG")
	ErrDeptDocSize     = errors.New("размер файла превышает 10 МБ")
	// Документы сотрудника (п. 4.2.3)
	ErrEmployeeDocNotFound = errors.New("документ сотрудника не найден")
	ErrEmployeeDocKind     = errors.New("неизвестный вид документа")
	ErrEmployeeDocType     = errors.New("допустимые форматы: PDF, JPG, PNG")
	ErrEmployeeDocSize     = errors.New("размер файла превышает 10 МБ")
)

var (
	rePhone = regexp.MustCompile(`^\+?\d[\d\s\-()]{9,19}$`)
	reEmail = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
)

// ActorContext — сведения о вызывающем для журнала операций.
type ActorContext struct {
	UserID    string
	Role      string
	ClientIP  string
	UserAgent string
}

// Service оркестрирует работу с персоналом и оргструктурой.
type Service struct {
	repo    *Repository
	storage storage.Provider
}

// NewService создаёт Service.
func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// SetStorage устанавливает провайдер хранения файлов (документы подразделения, п. 4.2.2).
func (s *Service) SetStorage(st storage.Provider) {
	s.storage = st
}

// ResolveScope определяет доступную область данных.
// Руководитель подразделения видит только своё поддерево (п. 3.1).
func (s *Service) ResolveScope(ctx context.Context, enterpriseID, userID, role string) (Scope, error) {
	scope := Scope{EnterpriseID: enterpriseID}
	if role != "department_head" {
		return scope, nil
	}
	path, err := s.repo.GetUserDepartmentPath(ctx, userID)
	if err != nil {
		return scope, err
	}
	if path == "" {
		scope.PathPrefix = "/__none__/"
		return scope, nil
	}
	scope.PathPrefix = path
	return scope, nil
}

// ─────────────────────────────────────────────────────────────────────────
// Оргструктура (п. 4.2.2)
// ─────────────────────────────────────────────────────────────────────────

// GetTree собирает дерево подразделений.
func (s *Service) GetTree(ctx context.Context, scope Scope) ([]*DepartmentNode, error) {
	nodes, err := s.repo.ListDepartmentNodes(ctx, scope)
	if err != nil {
		return nil, err
	}

	byID := make(map[string]*DepartmentNode, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}

	roots := make([]*DepartmentNode, 0)
	for _, n := range nodes {
		// Узел становится корневым и когда родителя нет, и когда родитель
		// за пределами области видимости (руководитель подразделения).
		if n.ParentID != nil {
			if parent, ok := byID[*n.ParentID]; ok {
				parent.Children = append(parent.Children, n)
				continue
			}
		}
		roots = append(roots, n)
	}
	return roots, nil
}

// GetFlatDepartments возвращает плоский список для выпадающих списков.
func (s *Service) GetFlatDepartments(ctx context.Context, scope Scope) ([]DepartmentOption, error) {
	return s.repo.ListDepartments(ctx, scope.EnterpriseID, scope.PathPrefix)
}

// CreateDepartment создаёт узел дерева.
func (s *Service) CreateDepartment(ctx context.Context, scope Scope,
	req DepartmentCreateRequest, actor ActorContext) (*DepartmentNode, error) {

	req.Name = strings.TrimSpace(req.Name)
	req.Code = strings.TrimSpace(req.Code)
	if req.Name == "" {
		return nil, errors.New("название подразделения обязательно")
	}
	if !IsValidDepartmentType(req.DeptType) {
		return nil, ErrDeptType
	}

	// Проверяем родителя и будущую глубину.
	if req.ParentID != nil && *req.ParentID != "" {
		ok, err := s.repo.DepartmentInScope(ctx, scope, *req.ParentID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrDeptScopeOrNotFound(err)
		}
		_, depth, _, _, _, _, err := s.repo.GetDepartmentMeta(ctx, scope, *req.ParentID)
		if err != nil {
			return nil, err
		}
		if depth+1 > MaxDepartmentDepth {
			return nil, ErrDeptDepth
		}
	} else {
		req.ParentID = nil
		// Руководитель подразделения не может создавать корневые узлы.
		if scope.PathPrefix != "" {
			return nil, ErrDepartmentScope
		}
	}

	taken, err := s.repo.NameTakenAmongSiblings(ctx, scope.EnterpriseID, req.ParentID, req.Name, "")
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrDeptNameTaken
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("CreateDepartment begin tx: %w", err)
	}
	defer tx.Rollback()

	d := &Department{
		EnterpriseID: scope.EnterpriseID,
		ParentID:     req.ParentID,
		Name:         req.Name,
		Code:         req.Code,
		DeptType:     req.DeptType,
	}
	if err := s.repo.CreateDepartment(ctx, tx, d); err != nil {
		return nil, fmt.Errorf("CreateDepartment: %w", err)
	}

	if err := s.repo.LogDepartmentOperation(ctx, tx, scope.EnterpriseID, d.ID,
		OpDepartmentCreated, actor.UserID, nil, req.ParentID,
		toJSON(map[string]any{"name": d.Name, "dept_type": d.DeptType})); err != nil {
		return nil, err
	}
	if err := s.logAudit(ctx, tx, scope.EnterpriseID, actor, ActionDepartmentCreated,
		"department", d.ID, map[string]any{"name": d.Name}); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("CreateDepartment commit: %w", err)
	}
	return s.findNode(ctx, scope, d.ID)
}

// UpdateDepartment переименовывает узел, меняет тип и код.
func (s *Service) UpdateDepartment(ctx context.Context, scope Scope, id string,
	req DepartmentUpdateRequest, actor ActorContext) (*DepartmentNode, error) {

	req.Name = strings.TrimSpace(req.Name)
	req.Code = strings.TrimSpace(req.Code)
	if req.Name == "" {
		return nil, errors.New("название подразделения обязательно")
	}
	if !IsValidDepartmentType(req.DeptType) {
		return nil, ErrDeptType
	}

	_, _, parentID, oldName, _, _, err := s.repo.GetDepartmentMeta(ctx, scope, id)
	if err != nil {
		return nil, err
	}
	if oldName == "" {
		return nil, ErrDeptNotFound
	}

	taken, err := s.repo.NameTakenAmongSiblings(ctx, scope.EnterpriseID, parentID, req.Name, id)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrDeptNameTaken
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("UpdateDepartment begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.repo.UpdateDepartment(ctx, tx, id, req.Name, req.DeptType, req.Code); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrDeptNotFound
		}
		return nil, err
	}
	if err := s.repo.LogDepartmentOperation(ctx, tx, scope.EnterpriseID, id,
		OpDepartmentUpdated, actor.UserID, parentID, parentID,
		toJSON(map[string]any{"old_name": oldName, "new_name": req.Name})); err != nil {
		return nil, err
	}
	if err := s.logAudit(ctx, tx, scope.EnterpriseID, actor, ActionDepartmentUpdated,
		"department", id, map[string]any{"old": oldName, "new": req.Name}); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("UpdateDepartment commit: %w", err)
	}
	return s.findNode(ctx, scope, id)
}

// MoveDepartment переносит узел вместе с поддеревом.
func (s *Service) MoveDepartment(ctx context.Context, scope Scope, id string,
	req DepartmentMoveRequest, actor ActorContext) (*DepartmentNode, error) {

	path, depth, oldParent, name, _, _, err := s.repo.GetDepartmentMeta(ctx, scope, id)
	if err != nil {
		return nil, err
	}
	if name == "" {
		return nil, ErrDeptNotFound
	}

	newParent := req.ParentID
	if newParent != nil && *newParent == "" {
		newParent = nil
	}
	if samePointer(oldParent, newParent) {
		return nil, ErrDeptSameParent
	}

	var newDepth int
	if newParent == nil {
		if scope.PathPrefix != "" {
			return nil, ErrDepartmentScope
		}
		newDepth = 1
	} else {
		parentPath, parentDepth, _, parentName, _, _, err := s.repo.GetDepartmentMeta(ctx, scope, *newParent)
		if err != nil {
			return nil, err
		}
		if parentName == "" {
			return nil, ErrDeptNotFound
		}
		// Родитель не может находиться внутри перемещаемого поддерева —
		// иначе получится цикл. Триггеры БД это не проверяют.
		if strings.HasPrefix(parentPath, path) {
			return nil, ErrDeptCycle
		}
		newDepth = parentDepth + 1
	}

	// Глубина проверяется для всего поддерева: триггер контролирует лимит
	// только для самого узла, а потомкам пересчитывает глубину без проверки.
	maxDepth, err := s.repo.MaxSubtreeDepth(ctx, path)
	if err != nil {
		return nil, err
	}
	if newDepth+(maxDepth-depth) > MaxDepartmentDepth {
		return nil, ErrDeptDepth
	}

	taken, err := s.repo.NameTakenAmongSiblings(ctx, scope.EnterpriseID, newParent, name, id)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrDeptNameTaken
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("MoveDepartment begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.repo.MoveDepartment(ctx, tx, id, newParent); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrDeptNotFound
		}
		return nil, err
	}
	if err := s.repo.LogDepartmentOperation(ctx, tx, scope.EnterpriseID, id,
		OpDepartmentMoved, actor.UserID, oldParent, newParent,
		toJSON(map[string]any{"name": name})); err != nil {
		return nil, err
	}
	if err := s.logAudit(ctx, tx, scope.EnterpriseID, actor, ActionDepartmentMoved,
		"department", id, map[string]any{"name": name}); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("MoveDepartment commit: %w", err)
	}
	return s.findNode(ctx, scope, id)
}

// DeleteDepartment удаляет узел. Требует, чтобы он был пуст (п. 4.2.2).
func (s *Service) DeleteDepartment(ctx context.Context, scope Scope, id string, actor ActorContext) error {
	_, _, parentID, name, _, _, err := s.repo.GetDepartmentMeta(ctx, scope, id)
	if err != nil {
		return err
	}
	if name == "" {
		return ErrDeptNotFound
	}

	children, err := s.repo.CountChildren(ctx, id)
	if err != nil {
		return err
	}
	if children > 0 {
		return ErrDeptHasChild
	}

	// Считаем всех, включая уволенных: ссылка department_id остаётся,
	// и внешний ключ не даст удалить узел.
	staff, err := s.repo.CountEmployeesInDepartment(ctx, id)
	if err != nil {
		return err
	}
	if staff > 0 {
		return ErrDeptHasStaff
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("DeleteDepartment begin tx: %w", err)
	}
	defer tx.Rollback()

	// Журнал операций пишем до удаления: department_id ссылается на узел.
	if err := s.repo.LogDepartmentOperation(ctx, tx, scope.EnterpriseID, id,
		OpDepartmentDeleted, actor.UserID, parentID, nil,
		toJSON(map[string]any{"name": name})); err != nil {
		return err
	}
	if err := s.logAudit(ctx, tx, scope.EnterpriseID, actor, ActionDepartmentDeleted,
		"department", id, map[string]any{"name": name}); err != nil {
		return err
	}
	if err := s.repo.DeleteDepartment(ctx, tx, id); err != nil {
		if err == sql.ErrNoRows {
			return ErrDeptNotFound
		}
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("DeleteDepartment commit: %w", err)
	}
	return nil
}

// GetDepartmentDetails возвращает сводку по узлу.
func (s *Service) GetDepartmentDetails(ctx context.Context, scope Scope, id string) (*DepartmentDetails, error) {
	node, err := s.findNode(ctx, scope, id)
	if err != nil {
		return nil, err
	}

	path, _, _, _, createdAt, updatedAt, err := s.repo.GetDepartmentMeta(ctx, scope, id)
	if err != nil {
		return nil, err
	}
	names, err := s.repo.GetDepartmentPathNames(ctx, path)
	if err != nil {
		return nil, err
	}
	children, err := s.repo.CountChildren(ctx, id)
	if err != nil {
		return nil, err
	}

	return &DepartmentDetails{
		DepartmentNode: *node,
		ChildCount:     children,
		ActiveCount:    node.EmployeeCount,
		Path:           names,
		CreatedAt:      createdAt,
		UpdatedAt:      updatedAt,
	}, nil
}

// findNode возвращает узел без потомков.
func (s *Service) findNode(ctx context.Context, scope Scope, id string) (*DepartmentNode, error) {
	nodes, err := s.repo.ListDepartmentNodes(ctx, scope)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if n.ID == id {
			return n, nil
		}
	}
	return nil, ErrDeptNotFound
}

// ─────────────────────────────────────────────────────────────────────────
// Документы подразделения (п. 4.2.2)
// ─────────────────────────────────────────────────────────────────────────

// allowedDepartmentDocExt проверяет допустимость расширения файла.
func allowedDepartmentDocExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".pdf", ".png", ".jpg", ".jpeg":
		return true
	}
	return false
}

// ListDepartmentDocuments возвращает документы подразделения.
func (s *Service) ListDepartmentDocuments(ctx context.Context, scope Scope, departmentID string) ([]DepartmentDocument, error) {
	ok, err := s.repo.DepartmentInScope(ctx, scope, departmentID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrDeptScopeOrNotFound(err)
	}
	return s.repo.ListDepartmentDocuments(ctx, scope, departmentID)
}

// UploadDepartmentDocument сохраняет файл в хранилище и фиксирует запись
// в hr.department_documents. Допустимые форматы: PDF, PNG, JPG до 10 МБ.
func (s *Service) UploadDepartmentDocument(ctx context.Context, scope Scope, departmentID string,
	fileData []byte, fileName, mimeType string, fileSize int64, actor ActorContext) (*DepartmentDocument, error) {

	fileName = strings.TrimSpace(fileName)
	if fileName == "" {
		return nil, errors.New("имя файла обязательно")
	}
	if len(fileData) == 0 {
		return nil, errors.New("файл пуст")
	}
	if fileSize > MaxDepartmentDocumentBytes {
		return nil, ErrDeptDocSize
	}
	ext := filepath.Ext(fileName)
	if !allowedDepartmentDocExt(ext) {
		return nil, ErrDeptDocType
	}

	ok, err := s.repo.DepartmentInScope(ctx, scope, departmentID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrDeptScopeOrNotFound(err)
	}
	if s.storage == nil {
		return nil, errors.New("хранилище файлов не инициализировано")
	}

	doc := &DepartmentDocument{
		ID:            uuid.New().String(),
		DepartmentID:  departmentID,
		FileName:      fileName,
		FileSizeBytes: fileSize,
		MimeType:      mimeType,
		UploadedBy:    actor.UserID,
	}
	key := fmt.Sprintf("%s/departments/%s/%s%s", scope.EnterpriseID, departmentID, doc.ID, ext)
	if err := s.storage.Save(ctx, key, fileData); err != nil {
		return nil, fmt.Errorf("ошибка сохранения файла: %w", err)
	}
	doc.FileURL = key

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("UploadDepartmentDocument begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.repo.CreateDepartmentDocument(ctx, tx, doc); err != nil {
		return nil, fmt.Errorf("CreateDepartmentDocument: %w", err)
	}
	if err := s.logAudit(ctx, tx, scope.EnterpriseID, actor, ActionDepartmentDocumentAdded,
		"department", departmentID, map[string]any{"file": doc.FileName}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("UploadDepartmentDocument commit: %w", err)
	}

	doc.FileURL = "" // не отдаём ключ хранилища клиенту
	return doc, nil
}

// GetDepartmentDocument возвращает документ подразделения.
// Возвращает (nil, nil) если документ не найден или вне области видимости.
func (s *Service) GetDepartmentDocument(ctx context.Context, scope Scope, departmentID, docID string) (*DepartmentDocument, error) {
	ok, err := s.repo.DepartmentInScope(ctx, scope, departmentID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrDepartmentScope
	}
	return s.repo.GetDepartmentDocumentByID(ctx, scope, departmentID, docID)
}

// OpenDepartmentDocument открывает файл документа для чтения.
// Возвращает поток чтения (закрывается вызывающим) и метаданные документа.
func (s *Service) OpenDepartmentDocument(ctx context.Context, scope Scope, departmentID, docID string) (io.ReadCloser, *DepartmentDocument, error) {
	doc, err := s.GetDepartmentDocument(ctx, scope, departmentID, docID)
	if err != nil {
		return nil, nil, err
	}
	if doc == nil {
		return nil, nil, ErrDeptDocNotFound
	}
	if s.storage == nil {
		return nil, nil, errors.New("хранилище файлов не инициализировано")
	}
	if doc.FileURL == "" {
		return nil, nil, ErrDeptDocNotFound
	}
	rc, err := s.storage.Open(ctx, doc.FileURL)
	if err != nil {
		return nil, nil, fmt.Errorf("ошибка открытия файла: %w", err)
	}
	return rc, doc, nil
}

// DeleteDepartmentDocument удаляет документ из БД и файл из хранилища.
func (s *Service) DeleteDepartmentDocument(ctx context.Context, scope Scope, departmentID, docID string, actor ActorContext) error {
	doc, err := s.GetDepartmentDocument(ctx, scope, departmentID, docID)
	if err != nil {
		return err
	}
	if doc == nil {
		return ErrDeptDocNotFound
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("DeleteDepartmentDocument begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.repo.DeleteDepartmentDocument(ctx, tx, departmentID, docID); err != nil {
		return fmt.Errorf("DeleteDepartmentDocument: %w", err)
	}
	if err := s.logAudit(ctx, tx, scope.EnterpriseID, actor, ActionDepartmentDocumentRemoved,
		"department", departmentID, map[string]any{"file": doc.FileName}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("DeleteDepartmentDocument commit: %w", err)
	}

	if s.storage != nil && doc.FileURL != "" {
		_ = s.storage.Delete(ctx, doc.FileURL)
	}
	return nil
}

// ─────────────────────────────────────────────────────────────────────────
// Сотрудники (п. 4.2.3)
// ─────────────────────────────────────────────────────────────────────────

// ListEmployees возвращает страницу реестра.
func (s *Service) ListEmployees(ctx context.Context, scope Scope, f EmployeeFilter) (*EmployeeListResponse, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 || f.PageSize > 100 {
		f.PageSize = 20
	}
	if f.Status != "" && !isKnownStatus(f.Status) {
		return nil, ErrInvalidStatus
	}

	items, total, err := s.repo.ListEmployees(ctx, scope, f)
	if err != nil {
		return nil, err
	}
	return &EmployeeListResponse{Items: items, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

// GetStats возвращает счётчики реестра.
func (s *Service) GetStats(ctx context.Context, scope Scope) (*EmployeeStats, error) {
	return s.repo.GetEmployeeStats(ctx, scope)
}

// GetEmployee возвращает карточку сотрудника.
func (s *Service) GetEmployee(ctx context.Context, scope Scope, id string) (*EmployeeCard, error) {
	card, err := s.repo.GetEmployee(ctx, scope, id)
	if err != nil {
		return nil, err
	}
	if card == nil {
		return nil, ErrNotFound
	}
	return card, nil
}

// ListPositions возвращает справочник должностей.
func (s *Service) ListPositions(ctx context.Context, enterpriseID string) ([]PositionOption, error) {
	return s.repo.ListPositions(ctx, enterpriseID)
}

// ListDepartments возвращает подразделения в доступной области.
func (s *Service) ListDepartments(ctx context.Context, scope Scope) ([]DepartmentOption, error) {
	return s.repo.ListDepartments(ctx, scope.EnterpriseID, scope.PathPrefix)
}

// CreateEmployee создаёт карточку сотрудника (п. 4.2.3).
func (s *Service) CreateEmployee(ctx context.Context, scope Scope,
	req EmployeeCreateRequest, actor ActorContext) (*EmployeeCard, error) {

	req.FullName = strings.TrimSpace(req.FullName)
	req.TabNumber = strings.TrimSpace(req.TabNumber)
	req.Phone = strings.TrimSpace(req.Phone)
	req.Email = strings.TrimSpace(req.Email)
	req.PositionName = strings.TrimSpace(req.PositionName)

	if req.FullName == "" || req.TabNumber == "" {
		return nil, fmt.Errorf("ФИО и табельный номер обязательны")
	}
	if !rePhone.MatchString(req.Phone) {
		return nil, ErrInvalidPhone
	}
	if req.Email != "" && !reEmail.MatchString(req.Email) {
		return nil, ErrInvalidEmail
	}

	hireDate, err := ParseHireDate(req.HireDate)
	if err != nil {
		return nil, ErrInvalidDate
	}
	if hireDate.After(time.Now()) {
		return nil, ErrFutureDate
	}

	inScope, err := s.repo.DepartmentInScope(ctx, scope, req.DepartmentID)
	if err != nil {
		return nil, err
	}
	if !inScope {
		return nil, ErrDepartmentScope
	}

	taken, err := s.repo.TabNumberTaken(ctx, scope.EnterpriseID, req.TabNumber)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrTabNumberTaken
	}
	taken, err = s.repo.PhoneTaken(ctx, scope.EnterpriseID, req.Phone)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrPhoneTaken
	}
	if req.Email != "" {
		taken, err := s.repo.EmailTaken(ctx, scope.EnterpriseID, req.Email)
		if err != nil {
			return nil, err
		}
		if taken {
			return nil, ErrEmailTaken
		}
	}

	if req.PositionID == "" && req.PositionName == "" {
		return nil, ErrPositionEmpty
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("CreateEmployee begin tx: %w", err)
	}
	defer tx.Rollback()

	positionID := req.PositionID
	if positionID == "" {
		pos, err := s.repo.GetOrCreatePosition(ctx, tx, scope.EnterpriseID, req.PositionName)
		if err != nil {
			return nil, err
		}
		positionID = pos.ID
	} else {
		ok, err := s.repo.PositionExists(ctx, scope.EnterpriseID, positionID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrPositionUnknown
		}
	}

	emp := &Employee{
		EnterpriseID: scope.EnterpriseID,
		DepartmentID: req.DepartmentID,
		PositionID:   positionID,
		FullName:     req.FullName,
		TabNumber:    req.TabNumber,
		Phone:        req.Phone,
		Email:        req.Email,
		HireDate:     hireDate,
		Status:       EmployeeStatusActive,
	}
	if err := s.repo.CreateEmployee(ctx, tx, emp); err != nil {
		return nil, fmt.Errorf("CreateEmployee: %w", err)
	}
	if err := s.logAudit(ctx, tx, scope.EnterpriseID, actor, ActionEmployeeCreated,
		"employee", emp.ID, map[string]any{"tab_number": emp.TabNumber}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("CreateEmployee commit: %w", err)
	}

	return s.GetEmployee(ctx, scope, emp.ID)
}

// UpdateEmployee редактирует карточку сотрудника (п. 4.2.3, макет Б.8).
// Доступно администратору и кадровику. Проверяет уникальность табельного
// номера, телефона и email (кроме самой карточки), принадлежность
// подразделения области видимости и резолвит должность.
func (s *Service) UpdateEmployee(ctx context.Context, scope Scope, id string,
	req EmployeeUpdateRequest, actor ActorContext) (*EmployeeCard, error) {

	req.FullName = strings.TrimSpace(req.FullName)
	req.TabNumber = strings.TrimSpace(req.TabNumber)
	req.Phone = strings.TrimSpace(req.Phone)
	req.Email = strings.TrimSpace(req.Email)
	req.PositionName = strings.TrimSpace(req.PositionName)

	if req.FullName == "" || req.TabNumber == "" {
		return nil, fmt.Errorf("ФИО и табельный номер обязательны")
	}
	if !rePhone.MatchString(req.Phone) {
		return nil, ErrInvalidPhone
	}
	if req.Email != "" && !reEmail.MatchString(req.Email) {
		return nil, ErrInvalidEmail
	}

	hireDate, err := ParseHireDate(req.HireDate)
	if err != nil {
		return nil, ErrInvalidDate
	}
	if hireDate.After(time.Now()) {
		return nil, ErrFutureDate
	}

	inScope, err := s.repo.DepartmentInScope(ctx, scope, req.DepartmentID)
	if err != nil {
		return nil, err
	}
	if !inScope {
		return nil, ErrDepartmentScope
	}

	current, err := s.repo.GetEmployee(ctx, scope, id)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, ErrNotFound
	}

	taken, err := s.repo.TabNumberTakenExcl(ctx, scope.EnterpriseID, req.TabNumber, id)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrTabNumberTaken
	}
	taken, err = s.repo.PhoneTakenExcl(ctx, scope.EnterpriseID, req.Phone, id)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrPhoneTaken
	}
	if req.Email != "" {
		taken, err = s.repo.EmailTakenExcl(ctx, scope.EnterpriseID, req.Email, id)
		if err != nil {
			return nil, err
		}
		if taken {
			return nil, ErrEmailTaken
		}
	}

	if req.PositionID == "" && req.PositionName == "" {
		return nil, ErrPositionEmpty
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("UpdateEmployee begin tx: %w", err)
	}
	defer tx.Rollback()

	positionID := req.PositionID
	if positionID == "" {
		pos, err := s.repo.GetOrCreatePosition(ctx, tx, scope.EnterpriseID, req.PositionName)
		if err != nil {
			return nil, err
		}
		positionID = pos.ID
	} else {
		ok, err := s.repo.PositionExists(ctx, scope.EnterpriseID, positionID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrPositionUnknown
		}
	}

	if err := s.repo.UpdateEmployeeFields(ctx, tx, id, req.FullName, req.TabNumber,
		positionID, req.DepartmentID, hireDate, req.Phone, req.Email); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("UpdateEmployee: %w", err)
	}
	if err := s.logAudit(ctx, tx, scope.EnterpriseID, actor, ActionEmployeeUpdated,
		"employee", id, map[string]any{"tab_number": req.TabNumber}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("UpdateEmployee commit: %w", err)
	}
	return s.GetEmployee(ctx, scope, id)
}

// ListEmployeeStatusHistory возвращает историю смены статусов сотрудника
// (п. 4.2.3, макет Б.8 «История изменений»).
func (s *Service) ListEmployeeStatusHistory(ctx context.Context, scope Scope, id string) ([]EmployeeStatusHistoryItem, error) {
	card, err := s.repo.GetEmployee(ctx, scope, id)
	if err != nil {
		return nil, err
	}
	if card == nil {
		return nil, ErrNotFound
	}
	return s.repo.ListEmployeeStatusHistory(ctx, scope, id)
}

// ChangeStatus переводит сотрудника в архив, восстанавливает или увольняет.
func (s *Service) ChangeStatus(ctx context.Context, scope Scope, id string,
	req EmployeeStatusRequest, actor ActorContext) (*EmployeeCard, error) {

	if !isKnownStatus(req.Status) {
		return nil, ErrInvalidStatus
	}

	current, err := s.repo.GetEmployee(ctx, scope, id)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, ErrNotFound
	}
	if current.Status == req.Status {
		return current, nil
	}
	if current.Status == EmployeeStatusDismissed {
		return nil, ErrAlreadyDismissed
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("ChangeStatus begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.repo.SetEmployeeStatus(ctx, tx, id, req.Status, req.Reason); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if err := s.repo.AddStatusHistory(ctx, tx, id, current.Status, req.Status,
		req.Reason, actor.UserID); err != nil {
		return nil, err
	}

	action := ActionEmployeeArchived
	switch req.Status {
	case EmployeeStatusActive:
		action = ActionEmployeeRestored
	case EmployeeStatusDismissed:
		action = ActionEmployeeDismissed
	}
	if err := s.logAudit(ctx, tx, scope.EnterpriseID, actor, action, "employee", id,
		map[string]any{"old": current.Status, "new": req.Status, "reason": req.Reason}); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("ChangeStatus commit: %w", err)
	}
	return s.GetEmployee(ctx, scope, id)
}

// ─────────────────────────────────────────────────────────────────────────
// ─────────────────────────────────────────────────────────────────────────
// Документы сотрудника (п. 4.2.3)
// ─────────────────────────────────────────────────────────────────────────

// allowedEmployeeDocExt проверяет допустимость расширения файла документа.
func allowedEmployeeDocExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".pdf", ".jpg", ".jpeg", ".png":
		return true
	}
	return false
}

// employeeDocColumn возвращает имя колонки hr.employees для вида документа.
func employeeDocColumn(kind string) (string, error) {
	switch kind {
	case EmployeeDocumentJobInstruction:
		return "job_instruction_url", nil
	case EmployeeDocumentEmploymentContract:
		return "employment_contract_url", nil
	}
	return "", ErrEmployeeDocKind
}

// employeeDocLabel возвращает читаемое название документа для скачивания.
func employeeDocLabel(kind string) string {
	if kind == EmployeeDocumentEmploymentContract {
		return "Трудовой_договор"
	}
	return "Должностная_инструкция"
}

// employeeDocMime определяет MIME-тип по расширению файла.
func employeeDocMime(ext string) string {
	switch strings.ToLower(ext) {
	case ".pdf":
		return "application/pdf"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	}
	return "application/octet-stream"
}

// UploadEmployeeDocument прикрепляет должностную инструкцию или трудовой
// договор к карточке сотрудника (п. 4.2.3, макет Б.7). При повторной загрузке
// того же вида текущий файл удаляется из хранилища (замена), а колонка
// hr.employees обновляется. Допустимые форматы: PDF, JPG, PNG до 10 МБ.
func (s *Service) UploadEmployeeDocument(ctx context.Context, scope Scope, id, kind string,
	fileData []byte, fileName, mimeType string, fileSize int64, actor ActorContext) (*EmployeeDocumentMetadata, error) {

	column, err := employeeDocColumn(kind)
	if err != nil {
		return nil, err
	}
	fileName = strings.TrimSpace(fileName)
	if fileName == "" {
		return nil, errors.New("имя файла обязательно")
	}
	if len(fileData) == 0 {
		return nil, errors.New("файл пуст")
	}
	if fileSize > MaxEmployeeDocumentBytes {
		return nil, ErrEmployeeDocSize
	}
	ext := filepath.Ext(fileName)
	if !allowedEmployeeDocExt(ext) {
		return nil, ErrEmployeeDocType
	}
	if s.storage == nil {
		return nil, errors.New("хранилище файлов не инициализировано")
	}

	// Карточка должна существовать и быть в области видимости вызывающего.
	card, err := s.repo.GetEmployee(ctx, scope, id)
	if err != nil {
		return nil, err
	}
	if card == nil {
		return nil, ErrNotFound
	}

	// Замена: удаляем прежний файл этого вида из хранилища.
	oldURL := card.JobInstructionURL
	if kind == EmployeeDocumentEmploymentContract {
		oldURL = card.EmploymentContractURL
	}
	if oldURL != "" {
		_ = s.storage.Delete(ctx, oldURL)
	}

	key := fmt.Sprintf("%s/employees/%s/%s%s", scope.EnterpriseID, id, uuid.New().String(), ext)
	if err := s.storage.Save(ctx, key, fileData); err != nil {
		return nil, fmt.Errorf("ошибка сохранения файла: %w", err)
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("UploadEmployeeDocument begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.repo.SetEmployeeDocumentURL(ctx, tx, id, column, key); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("SetEmployeeDocumentURL: %w", err)
	}
	if err := s.logAudit(ctx, tx, scope.EnterpriseID, actor, ActionEmployeeDocumentAdded,
		"employee", id, map[string]any{"kind": kind, "file": fileName}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("UploadEmployeeDocument commit: %w", err)
	}

	return &EmployeeDocumentMetadata{
		Kind:          kind,
		FileName:      fileName,
		FileSizeBytes: fileSize,
		MimeType:      mimeType,
	}, nil
}

// OpenEmployeeDocument открывает файл документа сотрудника для чтения.
// Возвращает поток чтения (закрывается вызывающим) и метаданные. Имя файла
// и MIME-тип берутся из кода и расширения хранимого ключа.
func (s *Service) OpenEmployeeDocument(ctx context.Context, scope Scope, id, kind string) (io.ReadCloser, *EmployeeDocumentMetadata, error) {
	_, err := employeeDocColumn(kind)
	if err != nil {
		return nil, nil, err
	}
	card, err := s.repo.GetEmployee(ctx, scope, id)
	if err != nil {
		return nil, nil, err
	}
	if card == nil {
		return nil, nil, ErrNotFound
	}
	url := card.JobInstructionURL
	if kind == EmployeeDocumentEmploymentContract {
		url = card.EmploymentContractURL
	}
	if url == "" {
		return nil, nil, ErrEmployeeDocNotFound
	}
	if s.storage == nil {
		return nil, nil, errors.New("хранилище файлов не инициализировано")
	}
	rc, err := s.storage.Open(ctx, url)
	if err != nil {
		return nil, nil, fmt.Errorf("ошибка открытия файла: %w", err)
	}
	return rc, &EmployeeDocumentMetadata{
		Kind:     kind,
		FileName: employeeDocLabel(kind) + filepath.Ext(url),
		MimeType: employeeDocMime(filepath.Ext(url)),
	}, nil
}

// DeleteEmployeeDocument удаляет документ сотрудника: обнуляет колонку
// hr.employees и удаляет файл из хранилища (п. 4.2.3).
func (s *Service) DeleteEmployeeDocument(ctx context.Context, scope Scope, id, kind string, actor ActorContext) error {
	column, err := employeeDocColumn(kind)
	if err != nil {
		return err
	}
	card, err := s.repo.GetEmployee(ctx, scope, id)
	if err != nil {
		return err
	}
	if card == nil {
		return ErrNotFound
	}
	url := card.JobInstructionURL
	if kind == EmployeeDocumentEmploymentContract {
		url = card.EmploymentContractURL
	}
	if url == "" {
		return ErrEmployeeDocNotFound
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("DeleteEmployeeDocument begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.repo.SetEmployeeDocumentURL(ctx, tx, id, column, ""); err != nil {
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		return fmt.Errorf("SetEmployeeDocumentURL(delete): %w", err)
	}
	if err := s.logAudit(ctx, tx, scope.EnterpriseID, actor, ActionEmployeeDocumentRemoved,
		"employee", id, map[string]any{"kind": kind}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("DeleteEmployeeDocument commit: %w", err)
	}

	if s.storage != nil {
		_ = s.storage.Delete(ctx, url)
	}
	return nil
}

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

func isKnownStatus(s string) bool {
	return s == EmployeeStatusActive || s == EmployeeStatusArchived || s == EmployeeStatusDismissed
}

func samePointer(a, b *string) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func toJSON(v map[string]any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// ErrDeptScopeOrNotFound различает «нет доступа» и «не найдено» там,
// где по одному запросу это неотличимо.
func ErrDeptScopeOrNotFound(err error) error {
	if err != nil {
		return err
	}
	return ErrDeptNotFound
}

// ─────────────────────────────────────────────────────────────────────────
// Заметки и напоминания кадровика (п. 4.2.3.1)
// ─────────────────────────────────────────────────────────────────────────

// Ошибки заметок.
var (
	ErrNoteNotFound      = errors.New("заметка не найдена")
	ErrNoteForbidden     = errors.New("редактировать или удалять заметку может только её автор")
	ErrNoteTextTooLong   = errors.New("текст заметки не должен превышать 2000 символов")
	ErrNoteInvalidRef    = errors.New("привязка сотрудника или подразделения не найдена")
	ErrNoteInvalidTime   = errors.New("время напоминания указано в неверном формате")
	ErrNoteInvalidStatus = errors.New("недопустимый статус заметки")
)

const maxNoteTextLen = 2000

// ListNotes возвращает заметки предприятия с учётом фильтров.
// Статус «Просрочена» вычисляется на чтение: активная заметка с наступившим
// remind_at отдаётся как overdue (автопереход без фоновой задачи).
func (s *Service) ListNotes(ctx context.Context, enterpriseID string, f NoteFilter) ([]NoteItem, error) {
	return s.repo.ListNotes(ctx, enterpriseID, f)
}

// CreateNote создаёт заметку; автор — текущий пользователь (п. 4.2.3.1).
func (s *Service) CreateNote(ctx context.Context, enterpriseID string,
	req NoteCreateRequest, actor ActorContext) (*NoteItem, error) {

	req.Text = strings.TrimSpace(req.Text)
	if req.Text == "" {
		return nil, errors.New("текст заметки обязателен")
	}
	if len([]rune(req.Text)) > maxNoteTextLen {
		return nil, ErrNoteTextTooLong
	}

	empID, deptID, err := s.resolveNoteRefs(ctx, enterpriseID, req.EmployeeID, req.DepartmentID)
	if err != nil {
		return nil, err
	}

	remindAt, err := parseNoteRemind(req.RemindAt)
	if err != nil {
		return nil, err
	}

	note := &Note{
		ID:           uuid.New().String(),
		EnterpriseID: enterpriseID,
		AuthorUserID: actor.UserID,
		Text:         req.Text,
		EmployeeID:   empID,
		DepartmentID: deptID,
		RemindAt:     remindAt,
		Status:       NoteStatusActive,
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("CreateNote begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.repo.CreateNote(ctx, tx, note); err != nil {
		return nil, fmt.Errorf("CreateNote: %w", err)
	}
	if actor.UserID != "" {
		if err := s.logAudit(ctx, tx, enterpriseID, actor, ActionNoteCreated,
			"note", note.ID, map[string]any{"has_reminder": remindAt != nil}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("CreateNote commit: %w", err)
	}

	return s.repo.GetNote(ctx, enterpriseID, note.ID)
}

// UpdateNote редактирует заметку. Право на редактирование имеет только автор.
func (s *Service) UpdateNote(ctx context.Context, enterpriseID, id string,
	req NoteUpdateRequest, actor ActorContext) (*NoteItem, error) {

	req.Text = strings.TrimSpace(req.Text)
	if req.Text == "" {
		return nil, errors.New("текст заметки обязателен")
	}
	if len([]rune(req.Text)) > maxNoteTextLen {
		return nil, ErrNoteTextTooLong
	}

	current, err := s.repo.GetNote(ctx, enterpriseID, id)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, ErrNoteNotFound
	}
	if actor.UserID == "" || current.AuthorUserID != actor.UserID {
		return nil, ErrNoteForbidden
	}

	empID, deptID, err := s.resolveNoteRefs(ctx, enterpriseID, req.EmployeeID, req.DepartmentID)
	if err != nil {
		return nil, err
	}
	remindAt, err := parseNoteRemind(req.RemindAt)
	if err != nil {
		return nil, err
	}

	if err := s.repo.UpdateNote(ctx, enterpriseID, id, req.Text, empID, deptID, remindAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNoteNotFound
		}
		return nil, fmt.Errorf("UpdateNote: %w", err)
	}
	return s.repo.GetNote(ctx, enterpriseID, id)
}

// CompleteNote отмечает заметку выполненной. Доступно любому кадровику
// предприятия (не только автору). Повторная отметка идемпотентна.
func (s *Service) CompleteNote(ctx context.Context, enterpriseID, id string,
	req NoteCompleteRequest, actor ActorContext) (*NoteItem, error) {

	current, err := s.repo.GetNote(ctx, enterpriseID, id)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, ErrNoteNotFound
	}
	if req.Status != NoteStatusCompleted {
		return nil, ErrNoteInvalidStatus
	}
	if current.Status == NoteStatusCompleted {
		return current, nil
	}

	if err := s.repo.CompleteNote(ctx, enterpriseID, id, actor.UserID); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNoteNotFound
		}
		return nil, fmt.Errorf("CompleteNote: %w", err)
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("CompleteNote begin tx: %w", err)
	}
	defer tx.Rollback()
	if actor.UserID != "" {
		if err := s.logAudit(ctx, tx, enterpriseID, actor, ActionNoteCompleted,
			"note", id, nil); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("CompleteNote commit: %w", err)
	}
	return s.repo.GetNote(ctx, enterpriseID, id)
}

// DeleteNote удаляет заметку. Право на удаление имеет только автор.
func (s *Service) DeleteNote(ctx context.Context, enterpriseID, id string, actor ActorContext) error {
	current, err := s.repo.GetNote(ctx, enterpriseID, id)
	if err != nil {
		return err
	}
	if current == nil {
		return ErrNoteNotFound
	}
	if actor.UserID == "" || current.AuthorUserID != actor.UserID {
		return ErrNoteForbidden
	}
	return s.repo.DeleteNote(ctx, enterpriseID, id)
}

// resolveNoteRefs проверяет принадлежность привязок предприятию и приводит
// пустые строки к nil.
func (s *Service) resolveNoteRefs(ctx context.Context, enterpriseID string,
	empPtr, deptPtr *string) (*string, *string, error) {

	empID, err := normalizeRef(empPtr)
	if err != nil {
		return nil, nil, ErrNoteInvalidRef
	}
	deptID, err := normalizeRef(deptPtr)
	if err != nil {
		return nil, nil, ErrNoteInvalidRef
	}

	if empID != nil {
		ok, err := s.repo.EmployeeInEnterprise(ctx, enterpriseID, *empID)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			return nil, nil, ErrNoteInvalidRef
		}
	}
	if deptID != nil {
		ok, err := s.repo.DepartmentInScope(ctx, Scope{EnterpriseID: enterpriseID}, *deptID)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			return nil, nil, ErrNoteInvalidRef
		}
	}
	return empID, deptID, nil
}

// parseNoteRemind разбирает время напоминания (RFC3339). NULL/пусто — без напоминания.
func parseNoteRemind(raw *string) (*time.Time, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(*raw))
	if err != nil {
		return nil, ErrNoteInvalidTime
	}
	return &t, nil
}

func normalizeRef(p *string) (*string, error) {
	if p == nil {
		return nil, nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil, nil
	}
	return &v, nil
}
