// Package api собирает все маршруты приложения.
package api

import (
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	auditrepo "bbs-aptcms/backend/internal/audit"
	"bbs-aptcms/backend/internal/auth"
	"bbs-aptcms/backend/internal/config"
	"bbs-aptcms/backend/internal/database"
	"bbs-aptcms/backend/internal/enterprise"
	"bbs-aptcms/backend/internal/hr"
	"bbs-aptcms/backend/internal/middleware"
	"bbs-aptcms/backend/internal/migration"
	"bbs-aptcms/backend/internal/notification"
	"bbs-aptcms/backend/internal/platform"
	"bbs-aptcms/backend/internal/registry"
)

// SetupRouter создаёт и настраивает Gin-роутер со всеми маршрутами.
func SetupRouter(cfg config.Config, db *database.DB) *gin.Engine {
	router := gin.Default()
	// Логируем ошибочные ответы (5xx → error, 4xx → warn) в runtime-журнал.
	router.Use(middleware.ErrorLogger())

	// Health check
	router.GET("/health", func(c *gin.Context) {
		dbOk := db.Available()
		status := http.StatusOK
		if !dbOk {
			status = http.StatusServiceUnavailable
		}
		c.JSON(status, gin.H{
			"status": "ok",
			"db":     dbOk,
		})
	})

	// API группа
	apiGroup := router.Group("/api")

	// Auth маршруты
	authGroup := apiGroup.Group("/auth")
	auth.SetupAuth(db, cfg.Auth.JwtSecret, authGroup)

	// Личный кабинет предприятия (п. 4.2.1)
	enterpriseGroup := apiGroup.Group("/enterprise")
	enterprise.SetupEnterprise(db, cfg.Auth.JwtSecret, enterpriseGroup)

	// Персонал и оргструктура (п. 4.2.2, 4.2.3)
	hrGroup := apiGroup.Group("/hr")
	hr.SetupHR(db, cfg.Auth.JwtSecret, hrGroup)

	// Уведомления и центр уведомлений кадровика (п. 4.2.9)
	notification.SetupNotifications(db, cfg.Auth.JwtSecret, apiGroup)

	// Администрирование платформы (служебный контур, отдельный от арендаторов)
	platformGroup := apiGroup.Group("/platform")
	platform.SetupPlatform(db, cfg.Auth.JwtSecret, platformGroup)

	// Журнал операций (п. 4.2.14)
	auditGroup := apiGroup.Group("/audit")
	SetupAudit(db, cfg.Auth.JwtSecret, auditGroup)

	// Проверка реквизитов по ЕГРЮЛ и справочнику БИК ЦБ РФ (п. 4.2.12).
	// Маршруты публичные: вызываются с формы регистрации до входа в систему.
	registryGroup := apiGroup.Group("/registry")
	registry.SetupRegistry(db, registryGroup)

	// Setup группа (конфигурация)
	setupGroup := apiGroup.Group("/setup")
	setupGroup.Use(middleware.RequireDB())
	{
		// GET /api/setup/database — текущая конфигурация БД
		setupGroup.GET("/database", func(c *gin.Context) {
			currentCfg, err := config.Load()
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, currentCfg.Database)
		})

		// POST /api/setup/database — сохранить конфигурацию и перезагрузить пул
		setupGroup.POST("/database", func(c *gin.Context) {
			var dbCfg config.DatabaseConfig
			if err := c.ShouldBindJSON(&dbCfg); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
				return
			}

			// Сохраняем конфиг
			cfg.Database = dbCfg
			if err := config.Save(cfg); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}

			// Перезагружаем пул (hot-reload)
			closeOld, err := db.Reload(dbCfg)
			if err != nil {
				c.JSON(http.StatusBadGateway, gin.H{
					"ok":    false,
					"error": err.Error(),
				})
				return
			}
			// Закрываем старый пул через 60s (retired-пул)
			go func() {
				// TODO: в будущем — более умное управление retired-пулами
				closeOld()
			}()

			// Применяем миграции
			if err := applyMigrations(dbCfg); err != nil {
				slog.Error("Ошибка применения миграций после reload", "error", err)
			}

			c.JSON(http.StatusOK, gin.H{
				"ok":      true,
				"message": "Конфигурация БД сохранена, пул перезагружен",
			})
		})

		// POST /api/setup/database/test — проверить подключение
		setupGroup.POST("/database/test", func(c *gin.Context) {
			var testCfg config.DatabaseConfig
			if err := c.ShouldBindJSON(&testCfg); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
				return
			}
			// Создаём временный пул для проверки
			pool, err := openTestPool(testCfg)
			if err != nil {
				c.JSON(http.StatusBadGateway, gin.H{"ok": false, "error": err.Error()})
				return
			}
			pool.Close()
			c.JSON(http.StatusOK, gin.H{"ok": true, "message": "Подключение к БД успешно"})
		})
	}

	// Echo-text (для BackendPage, совместимость)
	apiGroup.POST("/echo-text", func(c *gin.Context) {
		var payload map[string]interface{}
		if err := c.ShouldBindJSON(&payload); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат JSON"})
			return
		}
		c.JSON(http.StatusOK, payload)
	})

	return router
}

// applyMigrations применяет миграции к указанной конфигурации БД.
func applyMigrations(dbCfg config.DatabaseConfig) error {
	return migration.Apply(dbCfg)
}

// SetupAudit настраивает маршруты для аудита.
func SetupAudit(db *database.DB, jwtSecret string, group *gin.RouterGroup) {
	repo := auditrepo.NewRepository(db.Pool())

	protected := group.Group("/")
	protected.Use(middleware.JWTAuth(jwtSecret), middleware.RequireDB())
	protected.Use(middleware.RequireActiveStatus())
	protected.Use(middleware.RequireRole("enterprise_admin")) // Только администратор предприятия может просматривать журнал
	{
		protected.GET("/logs", getAuditLogs(repo))
		protected.POST("/logs/export", logJournalExport(db))
	}
}

// getAuditLogs возвращает записи журнала с фильтрацией и пагинацией (п. 4.2.14).
func getAuditLogs(repo *auditrepo.Repository) func(*gin.Context) {
	return func(c *gin.Context) {
		// Пользователь уже проверен через middleware.RequireRole("enterprise_admin")
		// Извлекаем enterprise_id из контекста
		enterpriseID := middleware.EnterpriseID(c)
		if enterpriseID == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Не указан ID предприятия"})
			return
		}

		var req struct {
			FromDate   *string `form:"from_date"`
			ToDate     *string `form:"to_date"`
			User       *string `form:"user"`
			UserRole   *string `form:"user_role"`
			ActionType *string `form:"action_type"`
			EntityType *string `form:"entity_type"`
			Result     *string `form:"result"`
			SearchTerm *string `form:"search"`
			Sort       *string `form:"sort"`
			Page       *int    `form:"page,default=1"`
			Limit      *int    `form:"limit,default=20"`
		}

		if err := c.ShouldBindQuery(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Неверные параметры запроса"})
			return
		}

		filter := auditrepo.EntryFilter{
			EnterpriseID: enterpriseID,
			Page:         *req.Page,
			Limit:        *req.Limit,
			UserEmail:    req.User,
			UserRole:     req.UserRole,
			ActionType:   req.ActionType,
			EntityType:   req.EntityType,
			Result:       req.Result,
			SearchTerm:   req.SearchTerm,
		}
		if req.Sort != nil {
			filter.Sort = *req.Sort
		}

		// Парсим даты
		if req.FromDate != nil {
			if parsed, err := time.Parse("2006-01-02", *req.FromDate); err == nil {
				filter.FromDate = &parsed
			}
		}
		if req.ToDate != nil {
			if parsed, err := time.Parse("2006-01-02", *req.ToDate); err == nil {
				filter.ToDate = &parsed
			}
		}

		entries, total, err := repo.GetEntries(c.Request.Context(), filter)
		if err != nil {
			slog.Error("Error retrieving audit logs", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Ошибка получения журнала операций: %v", err)})
			return
		}

		// Сводные показатели за период для карточек макета А.12.
		// Ошибка сводки не критична — возвращаем нули вместе с данными.
		summary, err := repo.GetSummary(c.Request.Context(), enterpriseID, filter.FromDate, filter.ToDate)
		if err != nil {
			slog.Error("Error building audit summary", "error", err)
		}

		// Вычисляем общее количество страниц
		totalPages := 0
		if *req.Limit > 0 {
			totalPages = (total + *req.Limit - 1) / *req.Limit
		}

		c.JSON(http.StatusOK, gin.H{
			"entries": entries,
			"pagination": gin.H{
				"page":       *req.Page,
				"limit":      *req.Limit,
				"total":      total,
				"totalPages": totalPages,
			},
			"summary": summary,
		})
	}
}

// logJournalExport фиксирует факт выгрузки журнала отдельной записью
// в самом журнале — требование п. 4.2.14 ТЗ («Сам факт выгрузки журнала
// фиксируется в журнале отдельной записью»).
func logJournalExport(db *database.DB) func(*gin.Context) {
	return func(c *gin.Context) {
		enterpriseID := middleware.EnterpriseID(c)
		if enterpriseID == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Не указан ID предприятия"})
			return
		}

		var req struct {
			Format   string `json:"format"`
			Rows     int    `json:"rows"`
			FromDate string `json:"from_date"`
			ToDate   string `json:"to_date"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный формат запроса"})
			return
		}
		if req.Format == "" {
			req.Format = "csv"
		}

		tx, err := db.Pool().BeginTx(c.Request.Context(), nil)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось начать транзакцию"})
			return
		}
		defer func() { _ = tx.Rollback() }()

		entry := &auditrepo.AuditLogEntry{
			EnterpriseID: enterpriseID,
			Action:       "journal_exported",
			EntityType:   "audit_log",
			Details: map[string]any{
				"format":    req.Format,
				"rows":      req.Rows,
				"from_date": req.FromDate,
				"to_date":   req.ToDate,
				"result":    "success",
			},
			IPAddress: c.ClientIP(),
			UserAgent: c.Request.UserAgent(),
		}
		if uid := middleware.UserID(c); uid != "" {
			entry.ActorUserID = &uid
		}
		if role := middleware.UserRole(c); role != "" {
			entry.ActorRole = &role
		}

		if err := auditrepo.LogAudit(c.Request.Context(), tx, entry); err != nil {
			slog.Error("Failed to record journal export", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось зафиксировать выгрузку журнала"})
			return
		}
		if err := tx.Commit(); err != nil {
			slog.Error("Failed to commit journal export record", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось зафиксировать выгрузку журнала"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

// openTestPool создаёт временный пул для проверки подключения.
func openTestPool(cfg config.DatabaseConfig) (*sql.DB, error) {
	return database.OpenTempPool(cfg)
}
