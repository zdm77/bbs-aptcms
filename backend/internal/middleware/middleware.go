// Package middleware содержит HTTP-мидлвары.
// JWT-аутентификация, проверка ролей, проверка доступности БД.
package middleware

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"bbs-aptcms/backend/internal/database"
)

// ─────────────────────────────────────────────────────────────────────────
// Ключи контекста Gin
// ─────────────────────────────────────────────────────────────────────────

const (
	// ContextKeyUserID — ключ для user_id в gin.Context.
	ContextKeyUserID = "user_id"
	// ContextKeyEnterpriseID — ключ для enterprise_id в gin.Context.
	ContextKeyEnterpriseID = "enterprise_id"
	// ContextKeyRole — ключ для role в gin.Context.
	ContextKeyRole = "role"
	// ContextKeyStatus — ключ для status пользователя ("draft" для песочницы) в gin.Context.
	ContextKeyStatus = "user_status"
	// ContextKeyTokenID — ключ для token_id (jti) в gin.Context.
	ContextKeyTokenID = "token_id"
)

// DevJWTSecret — резервный секрет для локальной разработки.
// Должен совпадать с резервным значением в auth.NewTokenServiceFromSecret,
// иначе выпущенные токены не пройдут проверку.
const DevJWTSecret = "dev-secret-key-change-in-production-32bytes!"

// ─────────────────────────────────────────────────────────────────────────
// JWT claims
// ─────────────────────────────────────────────────────────────────────────

// Claims — кастомные JWT claims для access/refresh токенов.
type Claims struct {
	UserID       string `json:"user_id"`
	EnterpriseID string `json:"enterprise_id,omitempty"`
	Role         string `json:"role,omitempty"`
	Status       string `json:"status,omitempty"` // draft/active/blocked
	TokenType    string `json:"token_type"`       // "access" или "refresh"
	jwt.RegisteredClaims
}

// ─────────────────────────────────────────────────────────────────────────
// JWTAuth — middleware проверки Bearer JWT
// ─────────────────────────────────────────────────────────────────────────

// JWTAuth возвращает middleware, проверяющий JWT access token.
// Извлекает claims и сохраняет user_id/enterprise_id/role в контекст Gin.
//
// Пустой секрет НЕ отключает проверку: используется DevJWTSecret — то же
// резервное значение, которым подписываются токены при пустой конфигурации.
// Иначе запросы проходили бы без claims, и обработчики получали бы пустой
// enterprise_id.
func JWTAuth(jwtSecret string) gin.HandlerFunc {
	secret := jwtSecret
	if secret == "" {
		secret = DevJWTSecret
	}

	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			abortWithError(c, http.StatusUnauthorized, "требуется заголовок Authorization")
			return
		}

		tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
		if tokenStr == authHeader {
			abortWithError(c, http.StatusUnauthorized, "формат: Bearer <token>")
			return
		}

		claims := &Claims{}
		token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("неожиданный метод подписи: %v", t.Header["alg"])
			}
			return []byte(secret), nil
		})

		if err != nil || !token.Valid {
			abortWithError(c, http.StatusUnauthorized, "неверный или истёкший токен")
			return
		}

		if claims.TokenType != "access" {
			abortWithError(c, http.StatusUnauthorized, "неверный тип токена")
			return
		}

		if claims.EnterpriseID == "" {
			abortWithError(c, http.StatusUnauthorized, "токен не содержит предприятия")
			return
		}

		c.Set(ContextKeyUserID, claims.UserID)
		c.Set(ContextKeyEnterpriseID, claims.EnterpriseID)
		if claims.Role != "" {
			c.Set(ContextKeyRole, claims.Role)
		}
		// Статус отсутствует в legacy-токенах → трактуем как "active".
		if claims.Status == "" {
			claims.Status = "active"
		}
		c.Set(ContextKeyStatus, claims.Status)
		c.Set(ContextKeyTokenID, claims.ID)

		c.Next()
	}
}

// ─────────────────────────────────────────────────────────────────────────
// RequireRole — middleware проверки роли
// ─────────────────────────────────────────────────────────────────────────

// RequireRole пропускает запрос только если роль из токена входит в список.
// Применяется после JWTAuth. Матрица прав — п. 3.1 ТЗ.
func RequireRole(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(roles))
	for _, r := range roles {
		allowed[r] = struct{}{}
	}

	return func(c *gin.Context) {
		role, ok := c.Get(ContextKeyRole)
		if !ok {
			abortWithError(c, http.StatusUnauthorized, "роль не определена")
			return
		}
		roleStr, _ := role.(string)
		if _, ok := allowed[roleStr]; !ok {
			abortWithError(c, http.StatusForbidden, "недостаточно прав для этого раздела")
			return
		}
		c.Next()
	}
}

// ─────────────────────────────────────────────────────────────────────────
// Извлечение контекста
// ─────────────────────────────────────────────────────────────────────────

// EnterpriseID возвращает идентификатор предприятия из контекста.
func EnterpriseID(c *gin.Context) string {
	v, ok := c.Get(ContextKeyEnterpriseID)
	if !ok {
		return ""
	}
	s, _ := v.(string)
	return s
}

// UserID возвращает идентификатор пользователя из контекста.
func UserID(c *gin.Context) string {
	v, ok := c.Get(ContextKeyUserID)
	if !ok {
		return ""
	}
	s, _ := v.(string)
	return s
}

// UserRole возвращает роль пользователя из контекста.
func UserRole(c *gin.Context) string {
	v, ok := c.Get(ContextKeyRole)
	if !ok {
		return ""
	}
	s, _ := v.(string)
	return s
}

// UserStatus возвращает статус пользователя из контекста ("active" по умолчанию).
func UserStatus(c *gin.Context) string {
	v, ok := c.Get(ContextKeyStatus)
	if !ok {
		return "active"
	}
	s, _ := v.(string)
	if s == "" {
		return "active"
	}
	return s
}

// ─────────────────────────────────────────────────────────────────────────
// RequireActiveStatus пропускает запрос только для аккаунтов со статусом
// "active". Блокирует draft/blocked-аккаунты от использования боевых
// эндпоинтов (создание данных, исходящие рассылки и т.п.). Отсутствие
// статуса (legacy-токен) трактуется как активный.
func RequireActiveStatus() gin.HandlerFunc {
	return func(c *gin.Context) {
		if st := UserStatus(c); st != "active" {
			abortWithError(c, http.StatusForbidden,
				"раздел доступен после создания организации (завершите регистрацию)")
			return
		}
		c.Next()
	}
}

// RequireDraft пропускает запрос только для аккаунтов песочницы (статус
// "draft"). Используется в маршрутах /api/draft/*.
func RequireDraft() gin.HandlerFunc {
	return func(c *gin.Context) {
		if UserStatus(c) != "draft" {
			abortWithError(c, http.StatusForbidden, "раздел доступен только в режиме «Попробовать»")
			return
		}
		c.Next()
	}
}

// RequireDB — middleware проверки доступности БД
// ─────────────────────────────────────────────────────────────────────────

// RequireDB возвращает middleware, проверяющий доступность БД.
func RequireDB() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !database.Available() {
			abortWithError(c, http.StatusServiceUnavailable, "база данных временно недоступна")
			return
		}
		c.Next()
	}
}

// abortWithError прерывает запрос с JSON-ошибкой.
func abortWithError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"error": message})
	c.Abort()
}
