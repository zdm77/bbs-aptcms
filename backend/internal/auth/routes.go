package auth

import (
	"time"

	"github.com/gin-gonic/gin"

	"bbs-aptcms/backend/internal/database"
	"bbs-aptcms/backend/internal/draft"
	"bbs-aptcms/backend/internal/enterprise"
	"bbs-aptcms/backend/internal/hr"
	"bbs-aptcms/backend/internal/middleware"
	"bbs-aptcms/backend/internal/notification"
	"bbs-aptcms/backend/internal/registry"
	"bbs-aptcms/backend/internal/settings"
)

// RegisterRoutes регистрирует маршруты auth-домена на группе /api/auth.
func RegisterRoutes(rg *gin.RouterGroup, svc *Service, jwtSecret string) {
	h := NewHandler(svc)

	// Публичные эндпоинты (без аутентификации)
	rg.GET("/check-user", h.CheckUser)
	rg.POST("/login", h.Login)
	rg.POST("/register", h.Register)
	rg.POST("/refresh", h.Refresh)
	// Классический вход: регистрация подтверждается одноразовым кодом; сброс пароля — ссылкой.
	rg.POST("/send-registration-code", h.SendRegistrationCode)
	rg.POST("/request-password-reset", h.RequestPasswordReset)
	rg.POST("/reset-password", h.ResetPassword)
	// Создание аккаунта демо-режима (новый пользователь, без предприятия).
	rg.POST("/demo-register", h.DemoRegister)

	// Защищённые эндпоинты (требуют JWT)
	protected := rg.Group("")
	protected.Use(middleware.JWTAuth(jwtSecret), middleware.RequireDB())
	{
		protected.GET("/me", h.Me)
		// Установка/смена пароля (доступна и active, и draft-пользователю).
		protected.POST("/set-password", h.SetPassword)
		// Привязка «Черновик → Пробный» доступна только draft-аккаунту.
		complete := protected.Group("")
		complete.Use(middleware.RequireDraft())
		{
			complete.POST("/complete-registration", h.CompleteRegistration)
		}
	}
}

// SetupAuth инициализирует зависимости auth-домена и регистрирует маршруты.
// Возвращает *Service для использования в других доменах.
func SetupAuth(db *database.DB, jwtSecret string, rg *gin.RouterGroup) *Service {
	pool := db.Pool()

	authRepo := NewRepository(pool)
	entRepo := enterprise.NewRepository(pool)
	hrRepo := hr.NewRepository(pool)
	draftRepo := draft.NewRepository(pool)
	tokenSvc := NewTokenServiceFromSecret(jwtSecret)

	// Email-канал для кода входа: реальный SMTP из config.SMTP; в dev без
	// настроек — заглушка (код логируется в stdout).
	var emailSvc EmailSender = notification.NewSMTPEmailSender(nil)

	registrySvc := registry.NewService(pool, settings.NewRepository(pool))

	svc := NewService(authRepo, entRepo, hrRepo, tokenSvc, emailSvc, draftRepo, registrySvc)

	RegisterRoutes(rg, svc, jwtSecret)
	return svc
}

// NewTokenServiceFromSecret создаёт TokenService из строки secret.
// Используется SetupAuth когда config ещё не загружен (на этапе сборки роутера).
func NewTokenServiceFromSecret(secret string) *TokenService {
	if secret == "" {
		secret = "dev-secret-key-change-in-production-32bytes!"
	}
	return &TokenService{
		secret:     []byte(secret),
		accessTTL:  15 * time.Minute,
		refreshTTL: 7 * 24 * time.Hour,
	}
}
