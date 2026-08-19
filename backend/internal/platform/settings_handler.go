package platform

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"bbs-aptcms/backend/internal/logging"
	"bbs-aptcms/backend/internal/settings"
)

// SettingsHandler обслуживает раздел «Настройки» в админке.
type SettingsHandler struct {
	repo *settings.Repository
	svc  *Service
}

// NewSettingsHandler создаёт SettingsHandler.
func NewSettingsHandler(repo *settings.Repository, svc *Service) *SettingsHandler {
	return &SettingsHandler{repo: repo, svc: svc}
}

// settingsUpdateRequest — сохранение группы значений.
type settingsUpdateRequest struct {
	Values map[string]string `json:"values" binding:"required"`
}

// ListSettings GET /api/platform/settings?category=keys
func (h *SettingsHandler) ListSettings(c *gin.Context) {
	items, err := h.repo.List(c.Request.Context(), c.Query("category"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, items)
}

// UpdateSettings PUT /api/platform/settings
//
// Пустая строка для секретного значения означает «оставить как есть»:
// текущее значение наружу не отдаётся, и форма не может прислать его обратно.
// Чтобы удалить секрет, есть отдельный вызов.
func (h *SettingsHandler) UpdateSettings(c *gin.Context) {
	actor := actorFrom(c)
	if actor.Role == RoleReadonly {
		c.JSON(http.StatusForbidden, gin.H{"error": ErrForbidden.Error()})
		return
	}

	var req settingsUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}

	ctx := c.Request.Context()

	// Проверяем права и валидируем значения для ключей, требующих особых условий
	for key, value := range req.Values {
		// Проверяем права: ключи storage.* могут менять только superadmin
		if strings.HasPrefix(key, "storage.") && actor.Role != RoleSuperadmin {
			c.JSON(http.StatusForbidden, gin.H{"error": ErrForbidden.Error()})
			return
		}

		// Валидируем значение, если для ключа предусмотрен валидатор
		if validator, exists := settingsValidators[key]; exists {
			if err := validator(value); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
		}
	}

	// Выполняем сохранение значений
	changed := make([]string, 0, len(req.Values))
	logLevelChanged := false
	for key, value := range req.Values {
		if err := h.repo.Set(ctx, key, value, actor.OperatorID); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if key == settings.KeyLogLevel {
			logLevelChanged = true
		}
		changed = append(changed, key)
	}

	// Уровень журналирования применяем сразу — без перезапуска сервера.
	// Ошибку не фаталим: настройка уже сохранена, следующий проход reconcile
	// (и повторное сохранение) применит значение.
	if logLevelChanged {
		logging.ApplyFromSettings(ctx, h.repo)
	}

	// В журнал пишем только состав изменённых ключей — значения секретные.
	_ = h.svc.repo.LogAction(ctx, nil, actor.OperatorID, ActionSettingsUpdated,
		"settings", "", "", map[string]any{"keys": changed},
		actor.ClientIP, actor.UserAgent)

	items, err := h.repo.List(ctx, c.Query("category"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, items)
}

// ClearSetting DELETE /api/platform/settings/:key
func (h *SettingsHandler) ClearSetting(c *gin.Context) {
	actor := actorFrom(c)
	if actor.Role != RoleSuperadmin {
		c.JSON(http.StatusForbidden, gin.H{"error": ErrForbidden.Error()})
		return
	}

	key := c.Param("key")
	if err := h.repo.Clear(c.Request.Context(), key, actor.OperatorID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	_ = h.svc.repo.LogAction(c.Request.Context(), nil, actor.OperatorID,
		ActionSettingsUpdated, "settings", "", "",
		map[string]any{"cleared": key}, actor.ClientIP, actor.UserAgent)

	c.JSON(http.StatusOK, gin.H{"ok": true})
}
