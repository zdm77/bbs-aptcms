package enterprise

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"

	"bbs-aptcms/backend/internal/middleware"
)

// Handler содержит HTTP-обработчики домена предприятия.
type Handler struct {
	svc *Service
}

// NewHandler создаёт Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// actorFrom собирает сведения о вызывающем для журнала операций.
func actorFrom(c *gin.Context) ActorContext {
	return ActorContext{
		UserID:    middleware.UserID(c),
		Role:      middleware.UserRole(c),
		ClientIP:  c.ClientIP(),
		UserAgent: c.GetHeader("User-Agent"),
	}
}

// respondError переводит доменные ошибки в HTTP-статусы.
func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrUserNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, ErrForeignUser):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, ErrLastAdmin), errors.Is(err, ErrDepartmentEmpty):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, ErrInvalidBIK), errors.Is(err, ErrInvalidAccount),
		errors.Is(err, ErrInvalidINN), errors.Is(err, ErrInvalidKPP),
		errors.Is(err, ErrInvalidRole), errors.Is(err, ErrInvalidStatus):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// GetProfile GET /api/enterprise/profile
func (h *Handler) GetProfile(c *gin.Context) {
	profile, err := h.svc.GetProfile(c.Request.Context(), middleware.EnterpriseID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, profile)
}

// UpdateProfile PUT /api/enterprise/profile
func (h *Handler) UpdateProfile(c *gin.Context) {
	var req ProfileUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}
	profile, err := h.svc.UpdateProfile(c.Request.Context(),
		middleware.EnterpriseID(c), req, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, profile)
}

// GetSettings GET /api/enterprise/settings
func (h *Handler) GetSettings(c *gin.Context) {
	settings, err := h.svc.GetSettings(c.Request.Context(), middleware.EnterpriseID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, settings)
}

// UpdateSettings PUT /api/enterprise/settings
func (h *Handler) UpdateSettings(c *gin.Context) {
	var req SettingsUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "часовой пояс и язык (ru/en) обязательны"})
		return
	}
	settings, err := h.svc.UpdateSettings(c.Request.Context(),
		middleware.EnterpriseID(c), req, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, settings)
}

// GetBankDetails GET /api/enterprise/bank-details
// Возвращает 204, если реквизиты ещё не заполнены (пробный тариф, п. 4.2.1).
func (h *Handler) GetBankDetails(c *gin.Context) {
	bd, err := h.svc.GetBankDetails(c.Request.Context(), middleware.EnterpriseID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	if bd == nil {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, bd)
}

// SaveBankDetails PUT /api/enterprise/bank-details
func (h *Handler) SaveBankDetails(c *gin.Context) {
	var req BankDetailsUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "заполнены не все обязательные поля реквизитов"})
		return
	}
	bd, err := h.svc.SaveBankDetails(c.Request.Context(),
		middleware.EnterpriseID(c), req, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, bd)
}

// GetBankHistory GET /api/enterprise/bank-details/history
func (h *Handler) GetBankHistory(c *gin.Context) {
	history, err := h.svc.GetBankHistory(c.Request.Context(), middleware.EnterpriseID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, history)
}

// ListUsers GET /api/enterprise/users
func (h *Handler) ListUsers(c *gin.Context) {
	users, err := h.svc.ListUsers(c.Request.Context(), middleware.EnterpriseID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, users)
}

// UpdateUser PATCH /api/enterprise/users/:id
func (h *Handler) UpdateUser(c *gin.Context) {
	userID := c.Param("id")
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не указан идентификатор пользователя"})
		return
	}
	var req UserUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}
	err := h.svc.UpdateUser(c.Request.Context(),
		middleware.EnterpriseID(c), userID, req, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ListDepartments GET /api/enterprise/departments
func (h *Handler) ListDepartments(c *gin.Context) {
	items, err := h.svc.ListDepartments(c.Request.Context(), middleware.EnterpriseID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

// ListBillingDocuments GET /api/enterprise/billing/documents
func (h *Handler) ListBillingDocuments(c *gin.Context) {
	docs, err := h.svc.ListBillingDocuments(c.Request.Context(), middleware.EnterpriseID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, docs)
}

// GenerateRenewalInvoice POST /api/enterprise/billing/documents/generate
// Формирует и сохраняет счёт на продление активной подписки текущего предприятия.
// Ошибки состояния (нет подписки, счёт уже сформирован, не заполнены реквизиты)
// возвращаются как HTTP 409.
func (h *Handler) GenerateRenewalInvoice(c *gin.Context) {
	doc, err := h.svc.GenerateRenewalInvoice(c.Request.Context(), middleware.EnterpriseID(c), actorFrom(c))
	if err != nil {
		log.Printf("GenerateRenewalInvoice: enterprise=%s err=%v", middleware.EnterpriseID(c), err)
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, doc)
}

// CreateBillingDocument POST /api/enterprise/billing/documents
func (h *Handler) CreateBillingDocument(c *gin.Context) {
	// Parse multipart form
	form, err := c.MultipartForm()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ошибка разбора multipart формы"})
		return
	}

	// Extract form values
	docType := c.PostForm("doc_type")
	docNumber := c.PostForm("doc_number")
	issuedAtStr := c.PostForm("issued_at")
	amountStr := c.PostForm("amount_rub")
	comment := c.PostForm("comment")
	parentDocID := c.PostForm("parent_doc_id")

	// Validate required fields
	if docType == "" || issuedAtStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "документ должен иметь тип и дату выставления"})
		return
	}

	// Parse dates and amounts
	issuedAt, err := parseDate(issuedAtStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "некорректный формат даты выставления"})
		return
	}

	amount, err := parseFloat(amountStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "некорректный формат суммы"})
		return
	}

	// Handle file upload if present
	var fileData []byte
	var fileName string
	var fileSize int64

	files := form.File["file"]
	if len(files) > 0 {
		file := files[0]
		// Validate file type (PDF)
		if file.Header.Get("Content-Type") != "application/pdf" {
			// Try to detect from extension as well
			if !strings.HasSuffix(strings.ToLower(file.Filename), ".pdf") {
				c.JSON(http.StatusBadRequest, gin.H{"error": "файл должен быть в формате PDF"})
				return
			}
		}

		// Open file to read content
		src, err := file.Open()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "ошибка открытия файла"})
			return
		}
		defer src.Close()

		fileData = make([]byte, file.Size)
		_, err = src.Read(fileData)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "ошибка чтения файла"})
			return
		}

		fileName = file.Filename
		fileSize = file.Size
	}

	// Validate file size (max 20MB)
	if fileSize > 20*1024*1024 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "размер файла превышает 20 МБ"})
		return
	}

	doc := &BillingDocument{
		EnterpriseID:    middleware.EnterpriseID(c),
		DocType:         DocType(docType),
		DocNumber:       docNumber,
		IssuedAt:        issuedAt,
		AmountRub:       FloatDecimal{decimal.NewFromFloat(amount)},
		PaymentStatus:   "unpaid",
		Comment:         comment,
		ParentDocID:     parentDocID,
		IsAutoGenerated: false,
	}

	// Validate document type
	validTypes := map[string]bool{
		"invoice": true, "upd": true, "contract": true,
		"supplement": true, "act": true,
	}
	if !validTypes[docType] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "некорректный тип документа"})
		return
	}

	result, err := h.svc.CreateBillingDocument(c.Request.Context(), doc, fileData, fileName, fileSize, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, result)
}

// GetBillingDocument GET /api/enterprise/billing/documents/:id
func (h *Handler) GetBillingDocument(c *gin.Context) {
	docID := c.Param("id")
	if docID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не указан идентификатор документа"})
		return
	}

	doc, err := h.svc.GetBillingDocumentByID(c.Request.Context(), docID, middleware.EnterpriseID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	if doc == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "документ не найден"})
		return
	}

	c.JSON(http.StatusOK, doc)
}

// UpdateBillingDocument PATCH /api/enterprise/billing/documents/:id
func (h *Handler) UpdateBillingDocument(c *gin.Context) {
	docID := c.Param("id")
	if docID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не указан идентификатор документа"})
		return
	}

	var updateReq struct {
		PaymentStatus *string `json:"paymentStatus"`
		PaidAt        *string `json:"paidAt"`
		Comment       *string `json:"comment"`
		ParentDocID   *string `json:"parentDocId"`
	}

	if err := c.ShouldBindJSON(&updateReq); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}

	doc, err := h.svc.GetBillingDocumentByID(c.Request.Context(), docID, middleware.EnterpriseID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	if doc == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "документ не найден"})
		return
	}

	// Apply updates
	if updateReq.PaymentStatus != nil {
		doc.PaymentStatus = *updateReq.PaymentStatus
	}
	if updateReq.PaidAt != nil {
		paidAt, err := parseDate(*updateReq.PaidAt)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "некорректный формат даты оплаты"})
			return
		}
		doc.PaidAt = &paidAt
	}
	if updateReq.Comment != nil {
		doc.Comment = *updateReq.Comment
	}
	if updateReq.ParentDocID != nil {
		doc.ParentDocID = *updateReq.ParentDocID
	}

	result, err := h.svc.UpdateBillingDocument(c.Request.Context(), doc, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, result)
}

// UploadBillingDocumentFile POST /api/enterprise/billing/documents/:id/file
func (h *Handler) UploadBillingDocumentFile(c *gin.Context) {
	docID := c.Param("id")
	if docID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не указан идентификатор документа"})
		return
	}

	// Parse multipart form
	form, err := c.MultipartForm()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ошибка разбора multipart формы"})
		return
	}

	// Get file from form
	files := form.File["file"]
	if len(files) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "файл не предоставлен"})
		return
	}

	file := files[0]

	// Validate file type (PDF)
	if file.Header.Get("Content-Type") != "application/pdf" {
		// Also check by extension
		if !strings.HasSuffix(strings.ToLower(file.Filename), ".pdf") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "файл должен быть в формате PDF"})
			return
		}
	}

	// Open file
	src, err := file.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "ошибка открытия файла"})
		return
	}
	defer src.Close()

	fileData := make([]byte, file.Size)
	_, err = src.Read(fileData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "ошибка чтения файла"})
		return
	}

	// Validate file size (max 20MB)
	if file.Size > 20*1024*1024 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "размер файла превышает 20 МБ"})
		return
	}

	// Check if document exists and belongs to enterprise
	doc, err := h.svc.GetBillingDocumentByID(c.Request.Context(), docID, middleware.EnterpriseID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	if doc == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "документ не найден"})
		return
	}

	// Check if allowed to upload file (not auto-generated and unpaid)
	if doc.IsAutoGenerated {
		c.JSON(http.StatusForbidden, gin.H{"error": "нельзя заменить файл у автосгенерированного документа"})
		return
	}

	if doc.PaymentStatus != "unpaid" {
		c.JSON(http.StatusForbidden, gin.H{"error": "нельзя заменить файл у оплаченного документа"})
		return
	}

	result, err := h.svc.ReplaceBillingDocumentFile(c.Request.Context(), doc, fileData, file.Filename, file.Size, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, result)
}

// DownloadBillingDocumentFile GET /api/enterprise/billing/documents/:id/file
func (h *Handler) DownloadBillingDocumentFile(c *gin.Context) {
	docID := c.Param("id")
	if docID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не указан идентификатор документа"})
		return
	}

	doc, err := h.svc.GetBillingDocumentByID(c.Request.Context(), docID, middleware.EnterpriseID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	if doc == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "документ не найден"})
		return
	}

	if doc.FileURL == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "файл документа не найден"})
		return
	}

	// Открываем файл из хранилища
	reader, size, err := h.svc.OpenBillingDocumentFile(c.Request.Context(), doc)
	if err != nil {
		respondError(c, err)
		return
	}
	defer reader.Close()

	// Имя файла для скачивания
	downloadName := "document.pdf"
	if doc.FileName != "" {
		downloadName = doc.FileName
	}

	// Отдаём файл
	c.DataFromReader(http.StatusOK, size, "application/pdf", reader, map[string]string{
		"Content-Disposition": fmt.Sprintf("attachment; filename=\"%s\"", downloadName),
	})
}

// DeleteBillingDocument DELETE /api/enterprise/billing/documents/:id
func (h *Handler) DeleteBillingDocument(c *gin.Context) {
	docID := c.Param("id")
	if docID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "не указан идентификатор документа"})
		return
	}

	doc, err := h.svc.GetBillingDocumentByID(c.Request.Context(), docID, middleware.EnterpriseID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	if doc == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "документ не найден"})
		return
	}

	// Check if allowed to delete (only unpaid)

	if doc.PaymentStatus != "unpaid" {
		c.JSON(http.StatusForbidden, gin.H{"error": "нельзя удалить оплаченный документ"})
		return
	}

	err = h.svc.DeleteBillingDocument(c.Request.Context(), doc, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// parseDate парсит дату в формате YYYY-MM-DD
func parseDate(dateStr string) (time.Time, error) {
	return time.Parse("2006-01-02", dateStr)
}

// parseFloat парсит число
func parseFloat(floatStr string) (float64, error) {
	if floatStr == "" {
		return 0, nil
	}
	return strconv.ParseFloat(floatStr, 64)
}
