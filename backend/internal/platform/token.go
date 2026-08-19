package platform

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Ключи контекста Gin.
const (
	ContextKeyOperatorID = "operator_id"
	ContextKeyRole       = "operator_role"
)

// Claims — токен оператора платформы.
//
// Контур намеренно отделён от арендаторского: TokenType здесь
// "platform_access", а middleware.JWTAuth требует "access" и наличие
// enterprise_id. Поэтому токен оператора не пройдёт на /api/hr и
// /api/enterprise, а арендаторский — на /api/platform.
type Claims struct {
	OperatorID string `json:"operator_id"`
	Role       string `json:"role"`
	TokenType  string `json:"token_type"`
	jwt.RegisteredClaims
}

// TokenService выпускает и проверяет токены оператора.
type TokenService struct {
	secret []byte
	ttl    time.Duration
}

// NewTokenService создаёт TokenService.
//
// Секрет производится от общего, но не совпадает с ним: подпись
// арендаторского токена не подойдёт для платформенного и наоборот.
func NewTokenService(baseSecret string) *TokenService {
	if baseSecret == "" {
		baseSecret = "dev-secret-key-change-in-production-32bytes!"
	}
	return &TokenService{
		secret: []byte(baseSecret + "::platform"),
		ttl:    8 * time.Hour,
	}
}

// Issue выпускает токен оператора.
func (s *TokenService) Issue(operatorID, role string) (string, error) {
	now := time.Now()
	claims := &Claims{
		OperatorID: operatorID,
		Role:       role,
		TokenType:  "platform_access",
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.New().String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.ttl)),
			Issuer:    "bbs-aptcms-platform",
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err != nil {
		return "", fmt.Errorf("Issue: %w", err)
	}
	return token, nil
}

// Verify проверяет токен оператора.
func (s *TokenService) Verify(tokenStr string) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("неожиданный метод подписи: %v", t.Header["alg"])
		}
		return s.secret, nil
	})
	if err != nil {
		return nil, fmt.Errorf("Verify: %w", err)
	}
	if !token.Valid || claims.TokenType != "platform_access" {
		return nil, fmt.Errorf("Verify: токен недействителен")
	}
	return claims, nil
}

// Auth — middleware проверки токена оператора.
func (s *TokenService) Auth() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" {
			abort(c, http.StatusUnauthorized, "требуется заголовок Authorization")
			return
		}
		tokenStr := strings.TrimPrefix(header, "Bearer ")
		if tokenStr == header {
			abort(c, http.StatusUnauthorized, "формат: Bearer <token>")
			return
		}
		claims, err := s.Verify(tokenStr)
		if err != nil {
			abort(c, http.StatusUnauthorized, "неверный или истёкший токен оператора")
			return
		}
		c.Set(ContextKeyOperatorID, claims.OperatorID)
		c.Set(ContextKeyRole, claims.Role)
		c.Next()
	}
}

func abort(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"error": message})
	c.Abort()
}
