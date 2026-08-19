package platform

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"bbs-aptcms/backend/internal/config"
)

// ServerConfigHandler обслуживает раздел «Сервер» в админке: настройки
// подключения к БД и параметры веб-сервера, хранящиеся в файле конфигурации.
type ServerConfigHandler struct {
	svc *Service
}

// NewServerConfigHandler создаёт ServerConfigHandler.
func NewServerConfigHandler(svc *Service) *ServerConfigHandler {
	return &ServerConfigHandler{svc: svc}
}

// serverConfigUpdateRequest — обновление конфигурации. Любое из полей
// опционально: изменяется только то, что передано.
type serverConfigUpdateRequest struct {
	Database *config.DatabaseConfig `json:"database"`
	Server   *config.ServerConfig   `json:"server"`
	SMTP     *config.SMTPConfig     `json:"smtp"`
}

// GetServerConfig GET /api/platform/server-config
//
// Возвращает текущее состояние файла конфигурации вместе с его путём.
// Пароль БД отдаётся администратору намеренно: это локальный серверный
// конфиг, который админ обязан уметь читать и править.
func (h *ServerConfigHandler) GetServerConfig(c *gin.Context) {
	cfg, err := config.Load()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	path, _ := config.ConfigPath()
	c.JSON(http.StatusOK, gin.H{
		"configPath": path,
		"database":   cfg.Database,
		"server":     cfg.Server,
		"smtp":       cfg.SMTP,
	})
}

// UpdateServerConfig POST /api/platform/server-config
//
// Сохраняет переданные блоки в файл конфигурации. Перезапуск сервера для
// применения изменений (и переподключение к БД) — ручной: сейчас конфиг
// только читается и пишется.
func (h *ServerConfigHandler) UpdateServerConfig(c *gin.Context) {
	actor := actorFrom(c)
	if actor.Role != RoleSuperadmin {
		c.JSON(http.StatusForbidden, gin.H{"error": ErrForbidden.Error()})
		return
	}

	var req serverConfigUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат запроса"})
		return
	}

	cfg, err := config.Load()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if req.Database != nil {
		if err := validateDatabaseConfig(*req.Database); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		cfg.Database = *req.Database
	}
	if req.Server != nil {
		if err := validateServerConfig(*req.Server); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		cfg.Server = *req.Server
	}
	if req.SMTP != nil {
		if err := validateSMTPConfig(*req.SMTP); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		cfg.SMTP = *req.SMTP
	}

	if err := config.Save(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	_ = h.svc.repo.LogAction(c.Request.Context(), nil, actor.OperatorID,
		ActionSettingsUpdated, "server_config", "", "",
		map[string]any{"saved": true}, actor.ClientIP, actor.UserAgent)

	path, _ := config.ConfigPath()
	c.JSON(http.StatusOK, gin.H{"ok": true, "configPath": path})
}

// validateDatabaseConfig проверяет ключевые поля конфигурации БД.
func validateDatabaseConfig(d config.DatabaseConfig) error {
	if strings.TrimSpace(d.Host) == "" {
		return errors.New("не указан хост БД")
	}
	if d.Port < 1 || d.Port > 65535 {
		return errors.New("порт БД должен быть числом от 1 до 65535")
	}
	if strings.TrimSpace(d.DBName) == "" {
		return errors.New("не указано имя базы данных")
	}
	return nil
}

// validateServerConfig проверяет порт веб-сервера.
func validateServerConfig(s config.ServerConfig) error {
	port := strings.TrimPrefix(strings.TrimSpace(s.Port), ":")
	if port == "" {
		return errors.New("не указан порт веб-сервера")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return errors.New("порт веб-сервера должен быть числом от 1 до 65535")
	}
	return nil
}

// validateSMTPConfig проверяет настройки SMTP-сервера.
func validateSMTPConfig(m config.SMTPConfig) error {
	if strings.TrimSpace(m.Host) == "" {
		return errors.New("не указан адрес SMTP-сервера")
	}
	if m.Port < 1 || m.Port > 65535 {
		return errors.New("порт SMTP-сервера должен быть числом от 1 до 65535")
	}
	if strings.TrimSpace(m.From) == "" {
		return errors.New("не указан email отправителя")
	}
	return nil
}
