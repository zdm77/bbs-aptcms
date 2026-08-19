package auth

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"bbs-aptcms/backend/internal/config"
	"bbs-aptcms/backend/internal/middleware"
)

// TokenService отвечает за выпуск и проверку JWT.
type TokenService struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
}

// NewTokenService создаёт TokenService из конфигурации.
func NewTokenService(cfg config.AuthConfig) *TokenService {
	secret := []byte(cfg.JwtSecret)
	if len(secret) == 0 {
		secret = []byte("dev-secret-key-change-in-production-32bytes!")
	}
	return &TokenService{
		secret:     secret,
		accessTTL:  cfg.AccessTokenTTL.TimeDuration(),
		refreshTTL: cfg.RefreshTokenTTL.TimeDuration(),
	}
}

// IssuePair выпускает пару access + refresh токенов.
func (s *TokenService) IssuePair(userID, enterpriseID, role, status string) (*TokenResponse, error) {
	now := time.Now()

	// Access token
	accessClaims := &middleware.Claims{
		UserID:       userID,
		EnterpriseID: enterpriseID,
		Role:         role,
		Status:       status,
		TokenType:    "access",
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.New().String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.accessTTL)),
			Issuer:    "bbs-aptcms",
		},
	}
	accessToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims).SignedString(s.secret)
	if err != nil {
		return nil, fmt.Errorf("IssuePair sign access: %w", err)
	}

	// Refresh token
	refreshClaims := &middleware.Claims{
		UserID:       userID,
		EnterpriseID: enterpriseID,
		Role:         role,
		Status:       status,
		TokenType:    "refresh",
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.New().String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.refreshTTL)),
			Issuer:    "bbs-aptcms",
		},
	}
	refreshToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims).SignedString(s.secret)
	if err != nil {
		return nil, fmt.Errorf("IssuePair sign refresh: %w", err)
	}

	return &TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
	}, nil
}

// Verify проверяет токен и возвращает claims.
// Принимает как access, так и refresh токены — вызывающий проверяет TokenType.
func (s *TokenService) Verify(tokenStr string) (*middleware.Claims, error) {
	claims := &middleware.Claims{}
	token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("неожиданный метод подписи: %v", t.Header["alg"])
		}
		return s.secret, nil
	})
	if err != nil {
		return nil, fmt.Errorf("Verify: %w", err)
	}
	if !token.Valid {
		return nil, fmt.Errorf("Verify: токен недействителен")
	}
	return claims, nil
}
