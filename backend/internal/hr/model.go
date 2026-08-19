// Package hr содержит модель HR-домена (сотрудники, отделы, должности).
package hr

import "time"

// Константы типов подразделений — значения ENUM hr.department_type (000007).
const (
	DepartmentTypeWorkshop   = "workshop"   // Цех
	DepartmentTypeSection    = "section"    // Участок
	DepartmentTypeBrigade    = "brigade"    // Бригада
	DepartmentTypeDepartment = "department" // Отдел
	DepartmentTypeSector     = "sector"     // Сектор
)

// MaxDepartmentDepth — предел вложенности из chk_department_depth (000007).
const MaxDepartmentDepth = 5

// ValidDepartmentTypes — допустимые значения dept_type.
var ValidDepartmentTypes = map[string]struct{}{
	DepartmentTypeWorkshop:   {},
	DepartmentTypeSection:    {},
	DepartmentTypeBrigade:    {},
	DepartmentTypeDepartment: {},
	DepartmentTypeSector:     {},
}

// IsValidDepartmentType проверяет допустимость типа подразделения.
func IsValidDepartmentType(t string) bool {
	_, ok := ValidDepartmentTypes[t]
	return ok
}

// Статусы сотрудника — значения ENUM hr.employee_status (000008).
const (
	EmployeeStatusActive    = "active"
	EmployeeStatusArchived  = "archived"
	EmployeeStatusDismissed = "dismissed"
)

// Действия для журнала аудита (значения ENUM auth.audit_action_type).
const (
	ActionEmployeeCreated   = "employee_created"
	ActionEmployeeUpdated   = "employee_updated"
	ActionEmployeeArchived  = "employee_archived"
	ActionEmployeeRestored  = "employee_restored"
	ActionEmployeeDismissed = "employee_dismissed"

	ActionDepartmentCreated = "department_created"
	ActionDepartmentUpdated = "department_updated"
	ActionDepartmentDeleted = "department_deleted"
	ActionDepartmentMoved   = "department_moved"
)

// Операции для hr.department_operations_log.
const (
	OpDepartmentCreated = "created"
	OpDepartmentUpdated = "updated"
	OpDepartmentMoved   = "moved"
	OpDepartmentDeleted = "deleted"
)

// Действия журнала аудита для документов подразделения (миграция 000030).
const (
	ActionDepartmentDocumentAdded   = "department_document_added"
	ActionDepartmentDocumentRemoved = "department_document_removed"
)

// Виды документов сотрудника — значения поля kind эндпоинта
// /api/hr/employees/:id/documents (п. 4.2.3). Соответствуют колонкам
// hr.employees.job_instruction_url и hr.employees.employment_contract_url.
const (
	EmployeeDocumentJobInstruction     = "job_instruction"
	EmployeeDocumentEmploymentContract = "employment_contract"
)

// Действия журнала аудита для документов сотрудника (миграция 000032).
const (
	ActionEmployeeDocumentAdded   = "employee_document_added"
	ActionEmployeeDocumentRemoved = "employee_document_removed"
)

// MaxEmployeeDocumentBytes — лимит размера файла документа сотрудника
// (п. 4.2.3, макет Б.7: PDF, JPG, PNG до 10 МБ).
const MaxEmployeeDocumentBytes = 10 * 1024 * 1024

// EmployeeDocumentMetadata — ответ загрузки документа сотрудника.
type EmployeeDocumentMetadata struct {
	Kind          string     `json:"kind"`
	FileName      string     `json:"fileName"`
	FileSizeBytes int64      `json:"fileSizeBytes"`
	MimeType      string     `json:"mimeType"`
	UploadedAt    *time.Time `json:"uploadedAt,omitempty"`
}

// MaxDepartmentDocumentBytes — лимит размера файла подразделения
// (п. 4.2.2: PDF, PNG, JPG до 10 МБ).
const MaxDepartmentDocumentBytes = 10 * 1024 * 1024

// Employee (hr.employees) — карточка сотрудника. Содержит ПДн (152-ФЗ).
type Employee struct {
	ID           string    `json:"id"`
	EnterpriseID string    `json:"enterprise_id"`
	DepartmentID string    `json:"department_id"`
	PositionID   string    `json:"position_id"`
	FullName     string    `json:"full_name"`
	TabNumber    string    `json:"tab_number"`
	Phone        string    `json:"phone,omitempty"`
	Email        string    `json:"email,omitempty"`
	PhotoURL     string    `json:"photo_url,omitempty"`
	HireDate     time.Time `json:"hire_date"`
	Status       string    `json:"status"`
}

// Department (hr.departments) — подразделение предприятия.
type Department struct {
	ID           string  `json:"id"`
	EnterpriseID string  `json:"enterprise_id"`
	ParentID     *string `json:"parent_id,omitempty"`
	Name         string  `json:"name"`
	Code         string  `json:"code"`
	DeptType     string  `json:"dept_type"`
}

// Position (hr.positions) — должность.
type Position struct {
	ID           string `json:"id"`
	EnterpriseID string `json:"enterprise_id"`
	Name         string `json:"name"`
}

// ─────────────────────────────────────────────────────────────────────────
// DTO: оргструктура (п. 4.2.2)
// ─────────────────────────────────────────────────────────────────────────

// DepartmentNode — узел дерева подразделений.
type DepartmentNode struct {
	ID       string  `json:"id"`
	ParentID *string `json:"parentId,omitempty"`
	Name     string  `json:"name"`
	Code     string  `json:"code,omitempty"`
	DeptType string  `json:"deptType"`
	Depth    int     `json:"depth"`

	// Руководитель назначается только через «Пользователи и роли» (п. 4.2.1),
	// здесь поле доступно для чтения.
	HeadUserID *string `json:"headUserId,omitempty"`
	HeadName   string  `json:"headName,omitempty"`
	HeadEmail  string  `json:"headEmail,omitempty"`

	// Сотрудники: непосредственно в узле и во всём поддереве.
	EmployeeCount int `json:"employeeCount"`
	SubtreeCount  int `json:"subtreeCount"`

	Children []*DepartmentNode `json:"children"`
}

// DepartmentCreateRequest — создание подразделения.
type DepartmentCreateRequest struct {
	Name     string  `json:"name" binding:"required"`
	ParentID *string `json:"parentId"`
	DeptType string  `json:"deptType" binding:"required"`
	Code     string  `json:"code"`
}

// DepartmentUpdateRequest — переименование, смена типа и кода.
type DepartmentUpdateRequest struct {
	Name     string `json:"name" binding:"required"`
	DeptType string `json:"deptType" binding:"required"`
	Code     string `json:"code"`
}

// DepartmentMoveRequest — перемещение узла в дереве.
// Пустой parentId означает перенос на верхний уровень.
type DepartmentMoveRequest struct {
	ParentID *string `json:"parentId"`
}

// DepartmentDetails — сводка по узлу для боковой панели.
type DepartmentDetails struct {
	DepartmentNode
	ChildCount  int       `json:"childCount"`
	ActiveCount int       `json:"activeCount"`
	Path        []string  `json:"path"` // от корня до узла включительно
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// ─────────────────────────────────────────────────────────────────────────
// DTO: сотрудники (п. 4.2.3)
// ─────────────────────────────────────────────────────────────────────────

// EmployeeListItem — строка реестра сотрудников.
type EmployeeListItem struct {
	ID          string     `json:"id"`
	FullName    string     `json:"fullName"`
	TabNumber   string     `json:"tabNumber"`
	Position    string     `json:"position"`
	Department  string     `json:"department"`
	HireDate    time.Time  `json:"hireDate"`
	Phone       string     `json:"phone"`
	Email       string     `json:"email"`
	PhotoURL    string     `json:"photoUrl,omitempty"`
	Status      string     `json:"status"`
	ArchivedAt  *time.Time `json:"archivedAt,omitempty"`
	DismissedAt *time.Time `json:"dismissedAt,omitempty"`
}

// EmployeeListResponse — страница реестра.
type EmployeeListResponse struct {
	Items    []EmployeeListItem `json:"items"`
	Total    int                `json:"total"`
	Page     int                `json:"page"`
	PageSize int                `json:"pageSize"`
}

// EmployeeStats — счётчики над таблицей.
type EmployeeStats struct {
	Total            int `json:"total"`
	Active           int `json:"active"`
	Archived         int `json:"archived"`
	DismissedLast90d int `json:"dismissedLast90d"`
}

// EmployeeCard — полная карточка сотрудника.
type EmployeeCard struct {
	ID                    string     `json:"id"`
	FullName              string     `json:"fullName"`
	TabNumber             string     `json:"tabNumber"`
	PositionID            string     `json:"positionId"`
	Position              string     `json:"position"`
	DepartmentID          string     `json:"departmentId"`
	Department            string     `json:"department"`
	HireDate              time.Time  `json:"hireDate"`
	Phone                 string     `json:"phone"`
	Email                 string     `json:"email"`
	PhotoURL              string     `json:"photoUrl,omitempty"`
	JobInstructionURL     string     `json:"jobInstructionUrl,omitempty"`
	EmploymentContractURL string     `json:"employmentContractUrl,omitempty"`
	Status                string     `json:"status"`
	StatusReason          string     `json:"statusReason,omitempty"`
	ArchivedAt            *time.Time `json:"archivedAt,omitempty"`
	DismissedAt           *time.Time `json:"dismissedAt,omitempty"`
	CreatedAt             time.Time  `json:"createdAt"`
	UpdatedAt             time.Time  `json:"updatedAt"`
}

// EmployeeCreateRequest — создание карточки (п. 4.2.3).
type EmployeeCreateRequest struct {
	FullName     string `json:"fullName" binding:"required"`
	TabNumber    string `json:"tabNumber" binding:"required"`
	PositionID   string `json:"positionId"`
	PositionName string `json:"positionName"`
	DepartmentID string `json:"departmentId" binding:"required"`
	HireDate     string `json:"hireDate" binding:"required"` // YYYY-MM-DD
	Phone        string `json:"phone" binding:"required"`
	Email        string `json:"email"`
}

// EmployeeStatusRequest — смена статуса сотрудника.
type EmployeeStatusRequest struct {
	Status string `json:"status" binding:"required"`
	Reason string `json:"reason"`
}

// EmployeeUpdateRequest — редактирование карточки сотрудника (п. 4.2.3,
// макет Б.8). Должность можно указать либо через positionId (из справочника),
// либо через positionName (новая, добавится в справочник).
type EmployeeUpdateRequest struct {
	FullName     string `json:"fullName"`
	TabNumber    string `json:"tabNumber"`
	PositionID   string `json:"positionId"`
	PositionName string `json:"positionName"`
	DepartmentID string `json:"departmentId"`
	HireDate     string `json:"hireDate"` // YYYY-MM-DD
	Phone        string `json:"phone"`
	Email        string `json:"email"`
}

// EmployeeStatusHistoryItem — запись истории смены статуса сотрудника
// (п. 4.2.3, макет Б.8 «История изменений»).
type EmployeeStatusHistoryItem struct {
	ID          int64     `json:"id"`
	OldStatus   string    `json:"oldStatus"`
	NewStatus   string    `json:"newStatus"`
	Reason      string    `json:"reason,omitempty"`
	ActorUserID string    `json:"actorUserId,omitempty"`
	ChangedAt   time.Time `json:"changedAt"`
}

// EmployeeFilter — параметры фильтрации реестра.
type EmployeeFilter struct {
	Search       string
	DepartmentID string
	PositionID   string
	Status       string
	Page         int
	PageSize     int
}

// PositionOption — элемент справочника должностей.
type PositionOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// DepartmentOption — плоский элемент списка подразделений для форм.
type DepartmentOption struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Depth int    `json:"depth"`
}

// Scope ограничивает выборку подразделением руководителя (п. 3.1).
// Пустой PathPrefix означает доступ ко всему предприятию.
type Scope struct {
	EnterpriseID string
	PathPrefix   string
}

// DepartmentDocument (hr.department_documents) — документ, прикреплённый
// к подразделению: распорядок работы, правила внутреннего распорядка,
// схемы эвакуации и пр. (п. 4.2.2).
type DepartmentDocument struct {
	ID            string    `json:"id"`
	DepartmentID  string    `json:"departmentId"`
	FileURL       string    `json:"-"` // ключ в хранилище, клиенту не отдаётся
	FileName      string    `json:"fileName"`
	FileSizeBytes int64     `json:"fileSizeBytes"`
	MimeType      string    `json:"mimeType"`
	Description   string    `json:"description,omitempty"`
	UploadedBy    string    `json:"uploadedBy"`
	UploadedAt    time.Time `json:"uploadedAt"`
}

// ─────────────────────────────────────────────────────────────────────────
// Заметки и напоминания кадровика (п. 4.2.3, 4.2.3.1)
// hr.notes (миграция 000009). Не видны сотрудникам и руководителям
// подразделений; редактировать/удалять может только автор.
// ─────────────────────────────────────────────────────────────────────────

// Note (hr.notes) — строка заметки.
type Note struct {
	ID           string     `json:"id"`
	EnterpriseID string     `json:"enterprise_id"`
	AuthorUserID string     `json:"author_user_id"`
	Text         string     `json:"text"`
	EmployeeID   *string    `json:"employee_id,omitempty"`
	DepartmentID *string    `json:"department_id,omitempty"`
	RemindAt     *time.Time `json:"remind_at,omitempty"`
	Status       string     `json:"status"`
	CompletedBy  *string    `json:"completed_by,omitempty"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// NoteItem — заметка в списке с денормализованными названиями для UI.
// Status — вычисляемый: «active», но с наступившим remind_at → «overdue».
type NoteItem struct {
	ID             string     `json:"id"`
	Text           string     `json:"text"`
	EmployeeID     *string    `json:"employeeId,omitempty"`
	EmployeeName   string     `json:"employeeName,omitempty"`
	DepartmentID   *string    `json:"departmentId,omitempty"`
	DepartmentName string     `json:"departmentName,omitempty"`
	AuthorUserID   string     `json:"authorUserId"`
	AuthorName     string     `json:"authorName"`
	RemindAt       *time.Time `json:"remindAt,omitempty"`
	Status         string     `json:"status"`
	CompletedBy    *string    `json:"completedBy,omitempty"`
	CompletedAt    *time.Time `json:"completedAt,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

// NoteFilter — параметры фильтрации списка заметок.
type NoteFilter struct {
	Text         string
	EmployeeID   string
	DepartmentID string
	AuthorID     string
}

// NoteCreateRequest — создание заметки (п. 4.2.3.1).
// Текст обязателен (до 2000 символов); привязки и напоминание опциональны
// и независимы: заметка может быть без привязки, с одной или с обеими.
type NoteCreateRequest struct {
	Text         string  `json:"text" binding:"required"`
	EmployeeID   *string `json:"employeeId"`
	DepartmentID *string `json:"departmentId"`
	RemindAt     *string `json:"remindAt"` // RFC3339; NULL/empty — без напоминания
}

// NoteUpdateRequest — редактирование заметки (только автор).
type NoteUpdateRequest struct {
	Text         string  `json:"text"`
	EmployeeID   *string `json:"employeeId"`
	DepartmentID *string `json:"departmentId"`
	RemindAt     *string `json:"remindAt"`
}

// NoteCompleteRequest — отметка заметки выполненной (любой кадровик).
type NoteCompleteRequest struct {
	Status string `json:"status"` // 'completed'
}

// Статусы заметки — значения ENUM hr.note_status (000009).
const (
	NoteStatusActive    = "active"    // Активна
	NoteStatusCompleted = "completed" // Выполнена
	NoteStatusOverdue   = "overdue"   // Просрочена (автопереход при наступлении remind_at)
)

// Действия журнала аудита для заметок (значения ENUM auth.audit_action_type).
const (
	ActionNoteCreated   = "note_created"
	ActionNoteCompleted = "note_completed"
)
