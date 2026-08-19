package notification

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"bbs-aptcms/backend/internal/middleware"
)

// Handler содержит HTTP-обработчики модуля уведомлений.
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

func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotificationNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, ErrNotificationForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, ErrNotificationActionUnsupported):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, ErrInvalidSnoozeTime):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// ListHandler GET /api/notifications
func (h *Handler) ListHandler(c *gin.Context) {
	f := NotificationFilter{
		Type:         c.Query("type"),
		DepartmentID: c.Query("departmentId"),
		CampaignID:   c.Query("campaignId"),
		Search:       c.Query("search"),
	}
	if v := c.Query("is_read"); v != "" {
		b := v == "true" || v == "1"
		f.IsRead = &b
	}
	if v := c.DefaultQuery("page", "1"); v != "" {
		f.Page, _ = strconv.Atoi(v)
	}
	if v := c.DefaultQuery("limit", "20"); v != "" {
		f.Limit, _ = strconv.Atoi(v)
	}
	if v := c.Query("from"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			f.From = &t
		}
	}
	if v := c.Query("to"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			f.To = &t
		}
	}
	if v := c.Query("since"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			f.Since = &t
		}
	}

	list, err := h.svc.List(c.Request.Context(),
		middleware.EnterpriseID(c), middleware.UserID(c), middleware.UserRole(c), f)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

// UnreadStatsHandler GET /api/notifications/unread-stats
func (h *Handler) UnreadStatsHandler(c *gin.Context) {
	stats, err := h.svc.UnreadStats(c.Request.Context(),
		middleware.EnterpriseID(c), middleware.UserID(c), middleware.UserRole(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, stats)
}

// MarkReadHandler PATCH /api/notifications/:id/read
func (h *Handler) MarkReadHandler(c *gin.Context) {
	if err := h.svc.MarkRead(c.Request.Context(),
		middleware.EnterpriseID(c), c.Param("id"), middleware.UserID(c)); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// MarkAllReadHandler PATCH /api/notifications/read-all
func (h *Handler) MarkAllReadHandler(c *gin.Context) {
	if err := h.svc.MarkAllRead(c.Request.Context(),
		middleware.EnterpriseID(c), middleware.UserID(c), middleware.UserRole(c), actorFrom(c)); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ActionHandler POST /api/notifications/:id/action
func (h *Handler) ActionHandler(c *gin.Context) {
	var req struct {
		Action string         `json:"action" binding:"required"`
		Params map[string]any `json:"params"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "укажите действие (action)"})
		return
	}
	res, err := h.svc.ApplyAction(c.Request.Context(),
		middleware.EnterpriseID(c), c.Param("id"), actorFrom(c), req.Action, req.Params)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}
