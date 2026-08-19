package platform

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Handler содержит HTTP-обработчики администрирования платформы.
type Handler struct {
	svc *Service
}

// NewHandler создаёт Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func actorFrom(c *gin.Context) ActorContext {
	id, _ := c.Get(ContextKeyOperatorID)
	role, _ := c.Get(ContextKeyRole)
	idStr, _ := id.(string)
	roleStr, _ := role.(string)
	return ActorContext{
		OperatorID: idStr,
		Role:       roleStr,
		ClientIP:   c.ClientIP(),
		UserAgent:  c.GetHeader("User-Agent"),
	}
}

func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrEnterpriseNotFound), errors.Is(err, ErrEmployeeNotFound),
		errors.Is(err, ErrUserNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, ErrInvalidCredentials), errors.Is(err, ErrOperatorDisabled):
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
	case errors.Is(err, ErrAlreadyBootstrapped):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, ErrInvalidDate), errors.Is(err, ErrPositionEmpty):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// BootstrapStatus GET /api/platform/bootstrap
func (h *Handler) BootstrapStatus(c *gin.Context) {
	status, err := h.svc.BootstrapStatus(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, status)
}

// Bootstrap POST /api/platform/bootstrap
func (h *Handler) Bootstrap(c *gin.Context) {
	var req BootstrapRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "укажите логин и пароль"})
		return
	}
	resp, err := h.svc.Bootstrap(c.Request.Context(), req, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, resp)
}

// Login POST /api/platform/login
func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "укажите логин и пароль"})
		return
	}
	resp, err := h.svc.Login(c.Request.Context(), req, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// Me GET /api/platform/me
func (h *Handler) Me(c *gin.Context) {
	actor := actorFrom(c)
	view, err := h.svc.GetOperator(c.Request.Context(), actor.OperatorID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

// ListEnterprises GET /api/platform/enterprises
func (h *Handler) ListEnterprises(c *gin.Context) {
	items, err := h.svc.ListEnterprises(c.Request.Context(), c.Query("search"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

// GetEnterprise GET /api/platform/enterprises/:id
func (h *Handler) GetEnterprise(c *gin.Context) {
	d, err := h.svc.GetEnterprise(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, d)
}

// UpdateEnterprise PATCH /api/platform/enterprises/:id
func (h *Handler) UpdateEnterprise(c *gin.Context) {
	var req EnterpriseUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "укажите наименование организации"})
		return
	}
	d, err := h.svc.UpdateEnterprise(c.Request.Context(), c.Param("id"), req, actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, d)
}

// DeleteEnterprise DELETE /api/platform/enterprises/:id
func (h *Handler) DeleteEnterprise(c *gin.Context) {
	report, err := h.svc.PurgeEnterprise(c.Request.Context(), c.Param("id"), actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, report)
}

// ListEmployees GET /api/platform/enterprises/:id/employees
func (h *Handler) ListEmployees(c *gin.Context) {
	items, err := h.svc.ListEmployees(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

// ListDepartments GET /api/platform/enterprises/:id/departments
func (h *Handler) ListDepartments(c *gin.Context) {
	items, err := h.svc.ListDepartments(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

// ListUsers GET /api/platform/enterprises/:id/users
func (h *Handler) ListUsers(c *gin.Context) {
	items, err := h.svc.ListUsers(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

// DeleteUser DELETE /api/platform/users/:id
func (h *Handler) DeleteUser(c *gin.Context) {
	if err := h.svc.PurgeUser(c.Request.Context(), c.Param("id"), actorFrom(c)); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// UpdateEmployee PATCH /api/platform/employees/:id
func (h *Handler) UpdateEmployee(c *gin.Context) {
	var req EmployeeUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "заполните обязательные поля"})
		return
	}
	if err := h.svc.UpdateEmployee(c.Request.Context(), c.Param("id"), req, actorFrom(c)); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// DeleteEmployee DELETE /api/platform/employees/:id
func (h *Handler) DeleteEmployee(c *gin.Context) {
	report, err := h.svc.PurgeEmployee(c.Request.Context(), c.Param("id"), actorFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, report)
}

// ResetUserPassword POST /api/platform/users/:id/password
func (h *Handler) ResetUserPassword(c *gin.Context) {
	var req PasswordResetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "укажите новый пароль"})
		return
	}
	if err := h.svc.ResetUserPassword(c.Request.Context(), c.Param("id"), req.Password, actorFrom(c)); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
