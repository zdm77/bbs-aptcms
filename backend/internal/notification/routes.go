package notification

import (
	"github.com/gin-gonic/gin"

	"bbs-aptcms/backend/internal/database"
	"bbs-aptcms/backend/internal/middleware"
)

// Роли с доступом к центру уведомлений кадровика (п. 4.2.9).
const (
	roleEnterpriseAdmin = "enterprise_admin"
	roleHrSpecialist    = "hr_specialist"
)

// SetupNotifications инициализирует зависимости и регистрирует маршруты
// модуля уведомлений на группе /api. Возвращает Service для воркера.
func SetupNotifications(db *database.DB, jwtSecret string, rg *gin.RouterGroup) *Service {
	repo := NewRepository(db.Pool())
	svc := NewService(repo)
	RegisterRoutes(rg, svc, jwtSecret)
	return svc
}

// RegisterRoutes регистрирует маршруты центра уведомлений (п. 4.2.9).
// Доступ: администратор и кадровик предприятия.
func RegisterRoutes(rg *gin.RouterGroup, svc *Service, jwtSecret string) {
	h := NewHandler(svc)

	group := rg.Group("/notifications")
	group.Use(middleware.JWTAuth(jwtSecret), middleware.RequireDB())
	group.Use(middleware.RequireActiveStatus())
	group.Use(middleware.RequireRole(roleEnterpriseAdmin, roleHrSpecialist))
	{
		group.GET("", h.ListHandler)
		group.GET("/unread-stats", h.UnreadStatsHandler)
		group.PATCH("/:id/read", h.MarkReadHandler)
		group.PATCH("/read-all", h.MarkAllReadHandler)
		group.POST("/:id/action", h.ActionHandler)
	}
}
