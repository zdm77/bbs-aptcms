package auth

import (
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"bbs-aptcms/backend/internal/middleware"
)

// Handler содержит HTTP-обработчики аутентификации.
type Handler struct {
	svc *Service
}

// NewHandler создаёт Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// CheckUser GET /api/auth/check-user?email=...
func (h *Handler) CheckUser(c *gin.Context) {
	email := c.Query("email")
	if email == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email обязателен"})
		return
	}
	exists, err := h.svc.CheckUserExists(c.Request.Context(), email)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"exists": exists})
}

// Login POST /api/auth/login
func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}
	resp, err := h.svc.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		status := http.StatusUnauthorized
		switch err {
		case ErrAccountLocked:
			status = http.StatusTooManyRequests
		case ErrEmailNotConfirmed:
			// Отдельный статус: аккаунт существует и пароль верный, но email
			// не подтверждён — фронтенd покажет экран с повторной отправкой.
			status = http.StatusForbidden
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// Register POST /api/auth/register
func (h *Handler) Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Println(err.Error())
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}
	dto := RegisterDTO{
		Email:                req.Email,
		Password:             req.Password,
		AdminFullName:        req.AdminFullName,
		AdminPhone:           req.AdminPhone,
		EnterpriseName:       req.EnterpriseName,
		INN:                  req.INN,
		OGRN:                 req.OGRN,
		LegalAddress:         req.LegalAddress,
		ActualAddress:        req.ActualAddress,
		Industry:             req.Industry,
		ContactPhone:         req.ContactPhone,
		ContactEmail:         req.ContactEmail,
		BIK:                  req.BIK,
		BankName:             req.BankName,
		CorrespondentAccount: req.CorrespondentAccount,
		CheckingAccount:      req.CheckingAccount,
		RecipientINN:         req.RecipientINN,
		RecipientName:        req.RecipientName,
		KPP:                  req.KPP,
		TariffID:             req.TariffID,
		PeriodMonths:         req.PeriodMonths,
		AutoRenew:            req.AutoRenew,
		ClientIP:             c.ClientIP(),
		UserAgent:            c.GetHeader("User-Agent"),
	}
	resp, err := h.svc.Register(c.Request.Context(), dto)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, resp)
}

// Refresh POST /api/auth/refresh
func (h *Handler) Refresh(c *gin.Context) {
	var req RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}
	resp, err := h.svc.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		status := http.StatusUnauthorized
		if err == ErrAccountLocked {
			status = http.StatusTooManyRequests
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// Me GET /api/auth/me
func (h *Handler) Me(c *gin.Context) {
	userID, _ := c.Get(middleware.ContextKeyUserID)
	uid, ok := userID.(string)
	if !ok || uid == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "не авторизован"})
		return
	}
	view, err := h.svc.GetUser(c.Request.Context(), uid)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, view)
}

// SendRegistrationCode POST /api/auth/send-registration-code
// Отправка одноразового кода подтверждения регистрации на email (кнопка «Выслать»).
func (h *Handler) SendRegistrationCode(c *gin.Context) {
	var req EmailRequest // { email }.
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}
	if err := h.svc.SendRegistrationCode(c.Request.Context(), req.Email, c.ClientIP(), c.GetHeader("User-Agent")); err != nil {
		status := http.StatusBadRequest
		switch err {
		case ErrEmailExists:
			status = http.StatusConflict
		case ErrResendTooSoon, ErrOTPRateLimit:
			status = http.StatusTooManyRequests
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "код отправлен на email"})
}

// requestPublicBaseURL — публичный базовый адрес из входящего запроса.
// Учитывает TLS и заголовки X-Forwarded-Proto/X-Forwarded-Host (за reverse-proxy),
// чтобы ссылки в письмах (сброс пароля) вели на реально доступный адрес.
func requestPublicBaseURL(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if p := c.GetHeader("X-Forwarded-Proto"); strings.HasPrefix(strings.ToLower(p), "https") {
		scheme = "https"
	}
	host := c.Request.Host
	if fh := c.GetHeader("X-Forwarded-Host"); fh != "" {
		host = fh
	}
	return scheme + "://" + host
}

// RequestPasswordReset POST /api/auth/request-password-reset
// Отправка письма со ссылкой сброса пароля.
func (h *Handler) RequestPasswordReset(c *gin.Context) {
	var req EmailRequest // { email }.
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}
	if err := h.svc.RequestPasswordReset(c.Request.Context(), req.Email, c.ClientIP(), c.GetHeader("User-Agent"), requestPublicBaseURL(c)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "если аккаунт с таким email существует, письмо отправлено"})
}

// ResetPassword POST /api/auth/reset-password
// Смена пароля по одноразовому токену из письма сброса.
func (h *Handler) ResetPassword(c *gin.Context) {
	var req ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}
	if err := h.svc.ResetPassword(c.Request.Context(), req.Token, req.Password, c.ClientIP(), c.GetHeader("User-Agent")); err != nil {
		status := http.StatusBadRequest
		if err == ErrInvalidPassword {
			status = http.StatusBadRequest
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "пароль изменён"})
}

// DemoRegister POST /api/auth/demo-register
// Классическая регистрация нового пользователя по паролю, подтверждаемая
// одноразовым кодом из письма. Создаёт draft-аккаунт (без предприятия) и
// выписывает токены входа; после логина пользователь выбирает режим.
func (h *Handler) DemoRegister(c *gin.Context) {
	var req DemoRegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}
	resp, err := h.svc.RegisterDemo(c.Request.Context(), req.Email, req.Password, req.Code, c.ClientIP(), c.GetHeader("User-Agent"))
	if err != nil {
		status := http.StatusBadRequest
		switch err {
		case ErrEmailExists:
			status = http.StatusConflict
		case ErrInvalidCode:
			status = http.StatusUnauthorized
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, resp)
}

// SetPassword POST /api/auth/set-password
// Задаёт пароль для штатного входа (аккаунт, вошедший по коду, пароля не имел).
func (h *Handler) SetPassword(c *gin.Context) {
	userID, _ := c.Get(middleware.ContextKeyUserID)
	uid, _ := userID.(string)
	if uid == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "не авторизован"})
		return
	}
	var req SetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}
	if err := h.svc.SetPassword(c.Request.Context(), uid, req.Password, req.CurrentPassword); err != nil {
		status := http.StatusBadRequest
		switch err {
		case ErrCurrentPasswordRequired, ErrInvalidCredentials, ErrInvalidPassword:
			status = http.StatusBadRequest
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "пароль установлен"})
}

// CompleteRegistration POST /api/auth/complete-registration
// Привязка draft-пользователя к реальному предприятию («Черновик → Пробный»).
func (h *Handler) CompleteRegistration(c *gin.Context) {
	userID, _ := c.Get(middleware.ContextKeyUserID)
	uid, _ := userID.(string)
	if uid == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "не авторизован"})
		return
	}
	var req CompleteRegistrationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}
	resp, err := h.svc.CompleteRegistration(c.Request.Context(), uid, req, c.ClientIP(), c.GetHeader("User-Agent"))
	if err != nil {
		status := http.StatusBadRequest
		switch err {
		case ErrINNAlreadyUsed:
			status = http.StatusConflict
		case ErrDraftNotFor:
			status = http.StatusForbidden
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, resp)
}
