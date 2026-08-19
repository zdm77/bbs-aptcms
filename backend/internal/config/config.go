// Package config содержит конфигурацию приложения.
// Определяет единую структуру Config с вложенными Database, Server, Auth.
// Загружается/сохраняется из/в JSON-файл в папке пользователя.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"log"
	"path/filepath"
	"strings"
	"time"
)

// configDirName — имя подкаталога в домашней папке пользователя.
const configDirName = "BBS-APTCMS"

// configFileName — имя файла конфигурации.
const configFileName = "config.json"

// Duration — обёртка over time.Duration с поддержкой JSON.
type Duration time.Duration

func (d Duration) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	if _, err := time.ParseDuration(s); err != nil {
		return err
	}
	return nil
}

func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Duration(d).String())
}

func (d Duration) TimeDuration() time.Duration {
	return time.Duration(d)
}

// ─────────────────────────────────────────────────────────────────────────
// Config — единая конфигурация приложения
// ─────────────────────────────────────────────────────────────────────────

// Config содержит все настройки приложения.
type Config struct {
	Database DatabaseConfig `json:"database"`
	Server   ServerConfig   `json:"server"`
	SMTP     SMTPConfig     `json:"smtp"`
	Auth     AuthConfig     `json:"auth"`
	// PublicURL — публичный базовый адрес фронтенда, используется для построения
	// ссылок подтверждения email и сброса пароля в исходящих письмах.
	PublicURL string `json:"public_url"`
}

// defaultConfig возвращает конфигурацию со значениями по умолчанию.
func defaultConfig() Config {
	return Config{
		Database: DatabaseConfig{
			Host:            "localhost",
			Port:            5432,
			User:            "postgres",
			Password:        "postgres",
			DBName:          "bbs-aptcms",
			SSLMode:         "disable",
			MaxOpenConns:    25,
			MaxIdleConns:    25,
			ConnMaxLifetime: Duration(5 * time.Minute),
			ConnMaxIdleTime: Duration(5 * time.Minute),
		},
		Server: ServerConfig{
			Port: "8080",
		},
		SMTP: SMTPConfig{
			Host: "",
			Port: 587,
		},
		Auth: AuthConfig{
			JwtSecret:       "dev-secret-key-change-in-production-32bytes!",
			AccessTokenTTL:  Duration(15 * time.Minute),
			RefreshTokenTTL: Duration(7 * 24 * time.Hour),
		},
	}
}

// Load загружает полную конфигурацию из JSON-файла.
// Если файл отсутствует, возвращает конфигурацию по умолчанию.
// Автоматически мигрирует старый плоский формат во вложенный.
func Load() (Config, error) {
	cfg := defaultConfig()

	path, err := ConfigPath()
	if err != nil {
		return cfg, err
	}

	log.Printf("Файл конфигурации: %s", path)

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Файла конфигурации нет - создаём с дефолтными значениями,
			// чтобы пользователь мог его увидеть и отредактировать.
			if saveErr := Save(cfg); saveErr != nil {
				return cfg, fmt.Errorf("конфигурация не найдена, не удалось создать файл %s: %w", path, saveErr)
			}
			log.Printf("Файл конфигурации отсутствовал, создан с дефолтными значениями: %s", path)
			return cfg, nil
		}
		return cfg, fmt.Errorf("не удалось прочитать файл конфигурации %s: %w", path, err)
	}

	// Определяем формат: если есть ключ "database" — новый, иначе плоский
	isNewFormat := hasJSONKey(data, "database")

	if isNewFormat {
		if err := json.Unmarshal(data, &cfg); err != nil {
			return cfg, fmt.Errorf("не удалось разобрать файл конфигурации %s: %w", path, err)
		}
		cfg.Server.Port = strings.TrimPrefix(cfg.Server.Port, ":")
		finalizeConfig(&cfg)
		return cfg, nil
	}

	// Старый плоский формат
	var flat flatConfig
	if err := json.Unmarshal(data, &flat); err != nil {
		return cfg, fmt.Errorf("не удалось разобрать файл конфигурации %s: %w", path, err)
	}

	// Мигрируем
	if flat.Host != "" || flat.ServerPort != "" {
		cfg.Database = DatabaseConfig{
			Host:            flat.Host,
			Port:            flat.Port,
			User:            flat.User,
			Password:        flat.Password,
			DBName:          flat.DBName,
			SSLMode:         flat.SSLMode,
			MaxOpenConns:    flat.MaxOpenConns,
			MaxIdleConns:    flat.MaxIdleConns,
			ConnMaxLifetime: flat.ConnMaxLifetime,
			ConnMaxIdleTime: flat.ConnMaxIdleTime,
		}
		cfg.Server = ServerConfig{
			Port: flat.ServerPort,
		}
		cfg.Server.Port = strings.TrimPrefix(cfg.Server.Port, ":")

		if saveErr := Save(cfg); saveErr != nil {
			return cfg, fmt.Errorf("конфигурация сконвертирована, но не сохранена: %w", saveErr)
		}
	}

	finalizeConfig(&cfg)
	return cfg, nil
}

// finalizeConfig вычисляет публичный базовый адрес фронтенда, если он не задан
// в конфиге, по порту web-сервера.
func finalizeConfig(cfg *Config) {
	if cfg.PublicURL == "" {
		cfg.PublicURL = "http://localhost:" + cfg.Server.Port
	}
}

// hasJSONKey проверяет наличие ключа верхнего уровня в JSON без полного разбора.
func hasJSONKey(data []byte, key string) bool {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return false
	}
	_, ok := raw[key]
	return ok
}

// Save сохраняет полную конфигурацию в JSON-файл.
func Save(cfg Config) error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("не удалось создать каталог %s: %w", dir, err)
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("не удалось сериализовать конфигурацию: %w", err)
	}

	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("не удалось записать файл конфигурации %s: %w", path, err)
	}

	return nil
}

// ConfigPath возвращает абсолютный путь к файлу конфигурации.
func ConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("не удалось определить домашнюю папку пользователя: %w", err)
	}
	return filepath.Join(home, configDirName, configFileName), nil
}

// DatabaseConfig содержит параметры подключения к PostgreSQL.
type DatabaseConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	DBName   string `json:"dbname"`
	SSLMode  string `json:"sslmode"`

	MaxOpenConns    int      `json:"max_open_conns"`
	MaxIdleConns    int      `json:"max_idle_conns"`
	ConnMaxLifetime Duration `json:"conn_max_lifetime"`
	ConnMaxIdleTime Duration `json:"conn_max_idle_time"`
}

// DSN возвращает строку подключения для PostgreSQL.
func (c DatabaseConfig) DSN() string {
	return fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		c.Host, c.Port, c.User, c.Password, c.DBName, c.SSLMode,
	)
}

// ─────────────────────────────────────────────────────────────────────────
// ServerConfig
// ─────────────────────────────────────────────────────────────────────────

// ServerConfig содержит параметры запуска HTTP-сервера.
type ServerConfig struct {
	Port string `json:"server_port"`
}

// ListenAddress возвращает адрес для прослушивания в формате ":порт".
func (c ServerConfig) ListenAddress() string {
	return ":" + c.Port
}

// ─────────────────────────────────────────────────────────────────────────
// SMTPConfig
// ─────────────────────────────────────────────────────────────────────────

// SMTPConfig содержит настройки почтового SMTP-сервера, с которого
// отправляются исходящие письма приложения.
type SMTPConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	From     string `json:"from"` // email-адрес отправителя
}

// ─────────────────────────────────────────────────────────────────────────
// AuthConfig
// ─────────────────────────────────────────────────────────────────────────

// AuthConfig содержит настройки JWT-аутентификации.
type AuthConfig struct {
	JwtSecret       string   `json:"jwt_secret"`
	AccessTokenTTL  Duration `json:"access_token_ttl"`
	RefreshTokenTTL Duration `json:"refresh_token_ttl"`
}

// ─────────────────────────────────────────────────────────────────────────
// Совместимые обёртки (устаревшие)
// Используются старым кодом (handler, main, migration).
// ─────────────────────────────────────────────────────────────────────────

// LoadDatabaseConfig загружает только DatabaseConfig из единого файла.
// Deprecated: используйте Load().
func LoadDatabaseConfig() (DatabaseConfig, error) {
	cfg, err := Load()
	if err != nil {
		return DatabaseConfig{}, err
	}
	return cfg.Database, nil
}

// SaveDatabaseConfig сохраняет DatabaseConfig в единый файл.
// Deprecated: используйте Save().
func SaveDatabaseConfig(dbCfg DatabaseConfig) error {
	cfg, err := Load()
	if err != nil {
		cfg = defaultConfig()
	}
	cfg.Database = dbCfg
	return Save(cfg)
}

// LoadServerConfig загружает только ServerConfig из единого файла.
// Deprecated: используйте Load().
func LoadServerConfig() (ServerConfig, error) {
	cfg, err := Load()
	if err != nil {
		return ServerConfig{}, err
	}
	return cfg.Server, nil
}

// SaveServerConfig сохраняет ServerConfig в единый файл.
// Deprecated: используйте Save().
func SaveServerConfig(srvCfg ServerConfig) error {
	cfg, err := Load()
	if err != nil {
		cfg = defaultConfig()
	}
	cfg.Server = srvCfg
	return Save(cfg)
}

// ─────────────────────────────────────────────────────────────────────────
// flatConfig — старый плоский формат (для миграции)
// ─────────────────────────────────────────────────────────────────────────

// flatConfig соответствует старому плоскому JSON до реструктуризации.
type flatConfig struct {
	Host            string   `json:"host"`
	Port            int      `json:"port"`
	User            string   `json:"user"`
	Password        string   `json:"password"`
	DBName          string   `json:"dbname"`
	SSLMode         string   `json:"sslmode"`
	MaxOpenConns    int      `json:"max_open_conns"`
	MaxIdleConns    int      `json:"max_idle_conns"`
	ConnMaxLifetime Duration `json:"conn_max_lifetime"`
	ConnMaxIdleTime Duration `json:"conn_max_idle_time"`
	ServerPort      string   `json:"server_port"`
}
