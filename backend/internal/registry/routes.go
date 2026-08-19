package registry

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"bbs-aptcms/backend/internal/database"
	"bbs-aptcms/backend/internal/middleware"
	"bbs-aptcms/backend/internal/settings"
)

// Handler содержит HTTP-обработчики проверки реквизитов.
type Handler struct {
	svc *Service
}

// NewHandler создаёт Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidINN), errors.Is(err, ErrInvalidBIC), errors.Is(err, ErrEmptySuggestion):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrBankNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, ErrDisabled):
		// 503, а не 500: сервис исправен, просто не настроен.
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
	case errors.Is(err, ErrRateLimited):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": err.Error()})
	case errors.Is(err, ErrBadToken), errors.Is(err, ErrQuotaOrForbidden):
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
	}
}

// Status GET /api/registry/status
// Позволяет форме понять, показывать ли автозаполнение вообще.
func (h *Handler) Status(c *gin.Context) {
	ctx := c.Request.Context()
	c.JSON(http.StatusOK, gin.H{
		"enabled":       h.svc.Enabled(ctx),
		"blockInactive": h.svc.BlockInactive(ctx),
	})
}

// LookupParty GET /api/registry/party?inn=...
func (h *Handler) LookupParty(c *gin.Context) {
	inn := strings.TrimSpace(c.Query("inn"))
	party, err := h.svc.LookupParty(c.Request.Context(), inn, c.ClientIP())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, party)
}

// LookupBank GET /api/registry/bank?bic=...
func (h *Handler) LookupBank(c *gin.Context) {
	bic := strings.TrimSpace(c.Query("bic"))
	bank, err := h.svc.LookupBank(c.Request.Context(), bic, c.ClientIP())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, bank)
}

// SuggestParty GET /api/registry/suggest-party?q=...
// Подбор организации по наименованию для автокомплита.
func (h *Handler) SuggestParty(c *gin.Context) {
	items, err := h.svc.SuggestParty(c.Request.Context(), c.Query("q"), c.ClientIP())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

// SuggestBank GET /api/registry/suggest-bank?q=...
// Подбор банка по наименованию для автокомплита.
func (h *Handler) SuggestBank(c *gin.Context) {
	items, err := h.svc.SuggestBank(c.Request.Context(), c.Query("q"), c.ClientIP())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

// RegisterRoutes регистрирует маршруты на группе /api/registry.
//
// Эндпоинты публичные: форма регистрации предприятия вызывает их до входа
// в систему. Ключ внешнего сервиса наружу не выходит — запрос уходит
// с сервера. Частота ограничена по адресу источника.
func RegisterRoutes(rg *gin.RouterGroup, svc *Service) {
	h := NewHandler(svc)

	rg.Use(middleware.RequireDB())
	rg.GET("/status", h.Status)
	rg.GET("/party", h.LookupParty)
	rg.GET("/bank", h.LookupBank)
	rg.GET("/suggest-party", h.SuggestParty)
	rg.GET("/suggest-bank", h.SuggestBank)
}

// SetupRegistry инициализирует зависимости и регистрирует маршруты.
func SetupRegistry(db *database.DB, rg *gin.RouterGroup) *Service {
	pool := db.Pool()
	svc := NewService(pool, settings.NewRepository(pool))
	RegisterRoutes(rg, svc)
	return svc
}
