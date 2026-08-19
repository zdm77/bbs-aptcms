package platform

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"bbs-aptcms/backend/internal/logging"
	"bbs-aptcms/backend/internal/settings"
)

// LogHandler обслуживает раздел «Журнал» в админке: просмотр дневных
// файлов runtime-журнала сервера.
type LogHandler struct {
	settingsRepo *settings.Repository
	svc          *Service
}

// NewLogHandler создаёт LogHandler.
func NewLogHandler(settingsRepo *settings.Repository, svc *Service) *LogHandler {
	return &LogHandler{settingsRepo: settingsRepo, svc: svc}
}

// listLogs GET /api/platform/logs
//
// Возвращает список доступных дневных файлов журнала (свежие первыми).
// Читать журнал могут любые операторы, кроме readonly.
func (h *LogHandler) listLogs(c *gin.Context) {
	actor := actorFrom(c)
	if actor.Role == RoleReadonly {
		c.JSON(http.StatusForbidden, gin.H{"error": ErrForbidden.Error()})
		return
	}

	days, err := logging.ListDays(c.Request.Context(), h.settingsRepo)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "не удалось получить список журналов: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, days)
}

// resolveLogRefs POST /api/platform/logs/resolve
//
// Вычисляет читаемые данные по ID из журнала: email/роль по user_id,
// название по enterprise_id. Неизвестные ID отсутствуют в ответе.
func (h *LogHandler) resolveLogRefs(c *gin.Context) {
	actor := actorFrom(c)
	if actor.Role == RoleReadonly {
		c.JSON(http.StatusForbidden, gin.H{"error": ErrForbidden.Error()})
		return
	}

	var req struct {
		UserIDs       []string `json:"userIds"`
		EnterpriseIDs []string `json:"enterpriseIds"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}

	ctx := c.Request.Context()
	users, err := h.svc.repo.ResolveLogUsers(ctx, req.UserIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "не удалось получить данные пользователей: " + err.Error()})
		return
	}
	enterprises, err := h.svc.repo.ResolveLogEnterprises(ctx, req.EnterpriseIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "не удалось получить данные предприятий: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"users":       users,
		"enterprises": enterprises,
	})
}

// getLogDay GET /api/platform/logs/:date?level=&offset=&limit=
//
// Возвращает построчно распарсенные записи журнала за день с фильтром
// по уровню и пагинацией (новые записи первыми).
func (h *LogHandler) getLogDay(c *gin.Context) {
	actor := actorFrom(c)
	if actor.Role == RoleReadonly {
		c.JSON(http.StatusForbidden, gin.H{"error": ErrForbidden.Error()})
		return
	}

	date := c.Param("date")
	if _, err := time.Parse("2006-01-02", date); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "некорректная дата, ожидается YYYY-MM-DD"})
		return
	}

	level := c.Query("level")
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "500"))
	if limit < 1 || limit > 2000 {
		limit = 500
	}

	entries, total, err := logging.ReadDay(c.Request.Context(), h.settingsRepo, date, level, offset, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "не удалось прочитать журнал: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"date":    date,
		"entries": entries,
		"pagination": gin.H{
			"offset": offset,
			"limit":  limit,
			"total":  total,
		},
	})
}