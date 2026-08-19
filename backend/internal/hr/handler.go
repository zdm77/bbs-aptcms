package hr

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"bbs-aptcms/backend/internal/middleware"
)

// Handler содержит HTTP-обработчики HR-домена.
type Handler struct {
	svc *Service
}

// NewHandler создаёт Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func actorFrom(c *gin.Context) ActorContext {
	return ActorContext{
		UserID:    middleware.UserID(c),
		Role:      middleware.UserRole(c),
		ClientIP:  c.ClientIP(),
		UserAgent: c.GetHeader("User-Agent"),
	}
}

func (h *Handler) scopeFrom(c *gin.Context) (Scope, error) {
	return h.svc.ResolveScope(c.Request.Context(),
		middleware.EnterpriseID(c), middleware.UserID(c), middleware.UserRole(c))
}

func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrDeptNotFound), errors.Is(err, ErrDeptDocNotFound),
		errors.Is(err, ErrEmployeeDocNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, ErrDepartmentScope):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, ErrTabNumberTaken), errors.Is(err, ErrPhoneTaken),
		errors.Is(err, ErrEmailTaken), errors.Is(err, ErrAlreadyDismissed),
		errors.Is(err, ErrDeptNameTaken),
		errors.Is(err, ErrDeptHasStaff), errors.Is(err, ErrDeptHasChild),
		errors.Is(err, ErrDeptCycle), errors.Is(err, ErrDeptSameParent):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, ErrInvalidDate), errors.Is(err, ErrFutureDate),
		errors.Is(err, ErrInvalidPhone), errors.Is(err, ErrInvalidEmail),
		errors.Is(err, ErrInvalidStatus), errors.Is(err, ErrPositionEmpty),
		errors.Is(err, ErrPositionUnknown), errors.Is(err, ErrDeptType),
		errors.Is(err, ErrDeptDepth), errors.Is(err, ErrDeptDocType),
		errors.Is(err, ErrEmployeeDocKind), errors.Is(err, ErrEmployeeDocType):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, ErrDeptDocSize), errors.Is(err, ErrEmployeeDocSize):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": err.Error()})
	case errors.Is(err, ErrNoteForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, ErrNoteInvalidRef), errors.Is(err, ErrNoteInvalidTime),
		errors.Is(err, ErrNoteTextTooLong), errors.Is(err, ErrNoteInvalidStatus):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// ─────────────────────────────────────────────────────────────────────────
// Оргструктура
// ─────────────────────────────────────────────────────────────────────────

// GetTree GET /api/hr/structure
func (h *Handler) GetTree(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}
	tree, err := h.svc.GetTree(c.Request.Context(), scope)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, tree)
}

// GetDepartmentDetails GET /api/hr/structure/:id
func (h *Handler) GetDepartmentDetails(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}
	details, err := h.svc.GetDepartmentDetails(c.Request.Context(), scope, c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, details)
}

// ListDepartmentDocuments GET /api/hr/structure/:id/documents
func (h *Handler) ListDepartmentDocuments(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}
	docs, err := h.svc.ListDepartmentDocuments(c.Request.Context(), scope, c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, docs)
}

// UploadDepartmentDocument POST /api/hr/structure/:id/documents
// multipart-форма с полем "file" (PDF, PNG, JPG до 10 МБ, п. 4.2.2).
func (h *Handler) UploadDepartmentDocument(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}

	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "файл не предоставлен"})
		return
	}
	if file.Size > MaxDepartmentDocumentBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "размер файла превышает 10 МБ"})
		return
	}

	src, err := file.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "ошибка открытия файла"})
		return
	}
	defer src.Close()

	data := make([]byte, file.Size)
	if _, err := io.ReadFull(src, data); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "ошибка чтения файла"})
		return
	}

	doc, err := h.svc.UploadDepartmentDocument(c.Request.Context(), scope, c.Param("id"),
		data, file.Filename, file.Header.Get("Content-Type"), file.Size, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, doc)
}

// DownloadDepartmentDocument GET /api/hr/structure/:id/documents/:docId
func (h *Handler) DownloadDepartmentDocument(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}
	rc, doc, err := h.svc.OpenDepartmentDocument(c.Request.Context(), scope, c.Param("id"), c.Param("docId"))
	if err != nil {
		respondError(c, err)
		return
	}
	defer rc.Close()

	c.DataFromReader(http.StatusOK, doc.FileSizeBytes, doc.MimeType, rc, map[string]string{
		"Content-Disposition": fmt.Sprintf("attachment; filename=\"%s\"", doc.FileName),
	})
}

// DeleteDepartmentDocument DELETE /api/hr/structure/:id/documents/:docId
func (h *Handler) DeleteDepartmentDocument(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}
	if err := h.svc.DeleteDepartmentDocument(c.Request.Context(), scope,
		c.Param("id"), c.Param("docId"), actorFrom(c)); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// CreateDepartment POST /api/hr/structure
func (h *Handler) CreateDepartment(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}
	var req DepartmentCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "укажите название и тип подразделения"})
		return
	}
	node, err := h.svc.CreateDepartment(c.Request.Context(), scope, req, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, node)
}

// UpdateDepartment PATCH /api/hr/structure/:id
func (h *Handler) UpdateDepartment(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}
	var req DepartmentUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "укажите название и тип подразделения"})
		return
	}
	node, err := h.svc.UpdateDepartment(c.Request.Context(), scope, c.Param("id"), req, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, node)
}

// MoveDepartment PATCH /api/hr/structure/:id/move
func (h *Handler) MoveDepartment(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}
	var req DepartmentMoveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}
	node, err := h.svc.MoveDepartment(c.Request.Context(), scope, c.Param("id"), req, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, node)
}

// DeleteDepartment DELETE /api/hr/structure/:id
func (h *Handler) DeleteDepartment(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}
	if err := h.svc.DeleteDepartment(c.Request.Context(), scope, c.Param("id"), actorFrom(c)); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ─────────────────────────────────────────────────────────────────────────
// Сотрудники
// ─────────────────────────────────────────────────────────────────────────

// ListEmployees GET /api/hr/employees
func (h *Handler) ListEmployees(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))

	filter := EmployeeFilter{
		Search:       c.Query("search"),
		DepartmentID: c.Query("departmentId"),
		PositionID:   c.Query("positionId"),
		Status:       c.Query("status"),
		Page:         page,
		PageSize:     pageSize,
	}

	resp, err := h.svc.ListEmployees(c.Request.Context(), scope, filter)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// GetStats GET /api/hr/employees/stats
func (h *Handler) GetStats(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}
	stats, err := h.svc.GetStats(c.Request.Context(), scope)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, stats)
}

// GetEmployee GET /api/hr/employees/:id
func (h *Handler) GetEmployee(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}
	card, err := h.svc.GetEmployee(c.Request.Context(), scope, c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, card)
}

// CreateEmployee POST /api/hr/employees
func (h *Handler) CreateEmployee(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}

	var req EmployeeCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "заполните обязательные поля: ФИО, табельный номер, подразделение, дата приёма, телефон",
		})
		return
	}

	card, err := h.svc.CreateEmployee(c.Request.Context(), scope, req, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, card)
}

// UpdateEmployee PATCH /api/hr/employees/:id
func (h *Handler) UpdateEmployee(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}
	var req EmployeeUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}
	card, err := h.svc.UpdateEmployee(c.Request.Context(), scope, c.Param("id"), req, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, card)
}

// ListStatusHistory GET /api/hr/employees/:id/history
func (h *Handler) ListStatusHistory(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}
	items, err := h.svc.ListEmployeeStatusHistory(c.Request.Context(), scope, c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

// ChangeStatus PATCH /api/hr/employees/:id/status
func (h *Handler) ChangeStatus(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}

	var req EmployeeStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не указан статус"})
		return
	}

	card, err := h.svc.ChangeStatus(c.Request.Context(), scope, c.Param("id"), req, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, card)
}

// ─────────────────────────────────────────────────────────────────────────
// Документы сотрудника (п. 4.2.3, макет Б.7)
// ─────────────────────────────────────────────────────────────────────────

// UploadEmployeeDocument POST /api/hr/employees/:id/documents
// multipart-форма с полями "file" и "kind" (job_instruction | employment_contract).
// PDF, JPG, PNG до 10 МБ.
func (h *Handler) UploadEmployeeDocument(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}

	kind := c.PostForm("kind")
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "файл не предоставлен"})
		return
	}
	if kind == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "укажите вид документа (kind)"})
		return
	}
	if file.Size > MaxEmployeeDocumentBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "размер файла превышает 10 МБ"})
		return
	}

	src, err := file.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "ошибка открытия файла"})
		return
	}
	defer src.Close()

	data := make([]byte, file.Size)
	if _, err := io.ReadFull(src, data); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "ошибка чтения файла"})
		return
	}

	meta, err := h.svc.UploadEmployeeDocument(c.Request.Context(), scope, c.Param("id"), kind,
		data, file.Filename, file.Header.Get("Content-Type"), file.Size, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, meta)
}

// DownloadEmployeeDocument GET /api/hr/employees/:id/documents/:kind
func (h *Handler) DownloadEmployeeDocument(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}
	rc, meta, err := h.svc.OpenEmployeeDocument(c.Request.Context(), scope, c.Param("id"), c.Param("kind"))
	if err != nil {
		respondError(c, err)
		return
	}
	defer rc.Close()

	data, err := io.ReadAll(rc)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "ошибка чтения файла"})
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", meta.FileName))
	c.Data(http.StatusOK, meta.MimeType, data)
}

// DeleteEmployeeDocument DELETE /api/hr/employees/:id/documents/:kind
func (h *Handler) DeleteEmployeeDocument(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}
	if err := h.svc.DeleteEmployeeDocument(c.Request.Context(), scope,
		c.Param("id"), c.Param("kind"), actorFrom(c)); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ListPositions GET /api/hr/positions
func (h *Handler) ListPositions(c *gin.Context) {
	items, err := h.svc.ListPositions(c.Request.Context(), middleware.EnterpriseID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

// ListDepartments GET /api/hr/departments
func (h *Handler) ListDepartments(c *gin.Context) {
	scope, err := h.scopeFrom(c)
	if err != nil {
		respondError(c, err)
		return
	}
	items, err := h.svc.ListDepartments(c.Request.Context(), scope)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

// ─────────────────────────────────────────────────────────────────────────────────
// Заметки и напоминания кадровика (п. 4.2.3.1)
// Доступно администратору и кадровику предприятия (не руководителю).
// ─────────────────────────────────────────────────────────────────────────

// ListNotes GET /api/hr/notes
// Параметры-фильтры: text, employeeId, departmentId, authorId (все опц.).
func (h *Handler) ListNotes(c *gin.Context) {
	filter := NoteFilter{
		Text:         c.Query("text"),
		EmployeeID:   c.Query("employeeId"),
		DepartmentID: c.Query("departmentId"),
		AuthorID:     c.Query("authorId"),
	}
	items, err := h.svc.ListNotes(c.Request.Context(), middleware.EnterpriseID(c), filter)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

// CreateNote POST /api/hr/notes
func (h *Handler) CreateNote(c *gin.Context) {
	var req NoteCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "укажите текст заметки"})
		return
	}
	item, err := h.svc.CreateNote(c.Request.Context(), middleware.EnterpriseID(c), req, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

// UpdateNote PATCH /api/hr/notes/:id (только автор)
func (h *Handler) UpdateNote(c *gin.Context) {
	var req NoteUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}
	item, err := h.svc.UpdateNote(c.Request.Context(), middleware.EnterpriseID(c), c.Param("id"), req, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

// CompleteNote PATCH /api/hr/notes/:id/complete (любой кадровик)
func (h *Handler) CompleteNote(c *gin.Context) {
	var req NoteCompleteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "укажите статус"})
		return
	}
	item, err := h.svc.CompleteNote(c.Request.Context(), middleware.EnterpriseID(c), c.Param("id"), req, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

// DeleteNote DELETE /api/hr/notes/:id (только автор)
func (h *Handler) DeleteNote(c *gin.Context) {
	if err := h.svc.DeleteNote(c.Request.Context(), middleware.EnterpriseID(c), c.Param("id"), actorFrom(c)); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
