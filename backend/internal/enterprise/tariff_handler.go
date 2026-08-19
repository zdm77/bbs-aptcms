package enterprise

import (
	"errors"
	"net/http"

	"bbs-aptcms/backend/internal/middleware"
	"github.com/gin-gonic/gin"
)

func (h *Handler) GetTariffCurrent(c *gin.Context) {
	res, err := h.svc.GetTariffCurrent(c.Request.Context(), middleware.EnterpriseID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) GetTariffUsage(c *gin.Context) {
	res, err := h.svc.GetTariffUsage(c.Request.Context(), middleware.EnterpriseID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) ListTariffPlans(c *gin.Context) {
	res, err := h.svc.ListTariffPlans(c.Request.Context(), middleware.EnterpriseID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) ChangeTariff(c *gin.Context) {
	var req ChangeTariffRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}
	res, err := h.svc.ChangeTariff(c.Request.Context(), middleware.EnterpriseID(c), req, actorFrom(c))
	if err != nil {
		var le *LimitsExceededError
		if errors.As(err, &le) {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "exceeded": le.Items})
			return
		}
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) SetAutoRenew(c *gin.Context) {
	var req struct {
		AutoRenew bool `json:"autoRenew"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат"})
		return
	}
	if err := h.svc.SetAutoRenew(c.Request.Context(), middleware.EnterpriseID(c), req.AutoRenew, actorFrom(c)); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
