package platform

import (
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"

	"bbs-aptcms/backend/internal/database"
	"bbs-aptcms/backend/internal/middleware"
	"bbs-aptcms/backend/internal/settings"
	"bbs-aptcms/backend/internal/storage"
)

// RegisterRoutes регистрирует маршруты администрирования на группе /api/platform.
func RegisterRoutes(rg *gin.RouterGroup, svc *Service, tokens *TokenService,
	settingsRepo *settings.Repository) {

	h := NewHandler(svc)
	sh := NewSettingsHandler(settingsRepo, svc)
	sch := NewServerConfigHandler(svc)
	lh := NewLogHandler(settingsRepo, svc)

	rg.Use(middleware.RequireDB())

	// Публичные: первичный запуск и вход.
	rg.GET("/bootstrap", h.BootstrapStatus)
	rg.POST("/bootstrap", h.Bootstrap)
	rg.POST("/login", h.Login)

	// Защищённые токеном оператора.
	auth := rg.Group("")
	auth.Use(tokens.Auth())
	{
		auth.GET("/me", h.Me)

		auth.GET("/enterprises", h.ListEnterprises)
		auth.GET("/enterprises/:id", h.GetEnterprise)
		auth.PATCH("/enterprises/:id", h.UpdateEnterprise)
		auth.DELETE("/enterprises/:id", h.DeleteEnterprise)
		auth.GET("/enterprises/:id/employees", h.ListEmployees)
		auth.GET("/enterprises/:id/departments", h.ListDepartments)
		auth.GET("/enterprises/:id/users", h.ListUsers)

		auth.PATCH("/employees/:id", h.UpdateEmployee)
		auth.DELETE("/employees/:id", h.DeleteEmployee)

		auth.POST("/users/:id/password", h.ResetUserPassword)
		auth.DELETE("/users/:id", h.DeleteUser)

		// Настройки продукта
		auth.GET("/settings", sh.ListSettings)
		auth.PUT("/settings", sh.UpdateSettings)
		auth.DELETE("/settings/:key", sh.ClearSetting)

		// Конфигурация сервера (Сервер БД и web)
		auth.GET("/server-config", sch.GetServerConfig)
		auth.POST("/server-config", sch.UpdateServerConfig)

		// Журнал сервера (runtime-логи, файлы по дням)
		auth.GET("/logs", lh.listLogs)
		auth.GET("/logs/:date", lh.getLogDay)
		auth.POST("/logs/resolve", lh.resolveLogRefs)
	}
}

// SetupPlatform инициализирует зависимости и регистрирует маршруты.
func SetupPlatform(db *database.DB, jwtSecret string, rg *gin.RouterGroup) *Service {
	pool := db.Pool()
	repo := NewRepository(pool)
	tokens := NewTokenService(jwtSecret)
	svc := NewService(repo, tokens)
	
	// Инициализируем хранилище файлов для удаления при удалении предприятия.
	settingsRepo := settings.NewRepository(pool)
	homeDir, _ := os.UserHomeDir()
	localFS := storage.NewLocalFS(settingsRepo, filepath.Join(homeDir, "BBS-APTCMS", "storage"))
	svc.SetStorage(localFS)
	
	RegisterRoutes(rg, svc, tokens, settingsRepo)
	return svc
}
