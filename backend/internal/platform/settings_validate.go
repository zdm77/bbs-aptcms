// Package platform содержит логику администрирования платформы.
package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// settingsValidators — валидаторы специфических ключей настроек.
// Ключ — значение platform.settings.key, значение — функция валидации.
var settingsValidators = map[string]func(string) error{
	"storage.root":  validateStorageRoot,
	"logging.level": validateLogLevel,
	"logging.path":  validateLogPath,
}

// validateLogLevel проверяет значение уровня журналирования.
func validateLogLevel(value string) error {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "debug", "info", "warn", "error":
		return nil
	default:
		return fmt.Errorf("недопустимый уровень журналирования %q: "+
			"ожидается debug, info, warn или error", value)
	}
}

// validateLogPath проверяет каталог файлов журнала.
// Пустое значение допустимо — означает каталог по умолчанию.
func validateLogPath(value string) error {
	if value == "" {
		return nil
	}
	return checkDirPath(value, "путь к журналу")
}

// checkDirPath проверяет, что переданный путь — абсолютный, нормализованный,
// без сегментов "..", и создаёт каталог, если его нет.
// what — имя настройки для сообщений об ошибке.
func checkDirPath(value, what string) error {
	if !filepath.IsAbs(value) {
		return fmt.Errorf("%s должен быть абсолютным: %s", what, value)
	}
	parts := strings.Split(filepath.ToSlash(value), "/")
	for _, part := range parts {
		if part == ".." {
			return fmt.Errorf("%s не должен содержать сегментов \"..\": %s", what, value)
		}
	}
	cleaned := filepath.Clean(value)
	if cleaned != value {
		return fmt.Errorf("%s должен быть нормализованным (используйте %s вместо %s)", what, cleaned, value)
	}
	if err := os.MkdirAll(value, 0o755); err != nil {
		return fmt.Errorf("не удалось создать каталог %s: %v", value, err)
	}
	return nil
}

// validateStorageRoot проверяет значение корня хранилища.
func validateStorageRoot(value string) error {
	// Пустое значение допустимо — означает использовать значение по умолчанию
	if value == "" {
		return nil
	}

	// Общие проверки пути (абсолютность, нормализация, безопасность) + создание каталога.
	if err := checkDirPath(value, "путь к хранилищу"); err != nil {
		return err
	}

	// Проверяем права записи: создадим и удалим временный файл
	tempFile := filepath.Join(value, ".validation_test")
	if err := os.WriteFile(tempFile, []byte("validation"), 0o644); err != nil {
		return fmt.Errorf("нет прав на запись в каталог %s: %v", value, err)
	}

	// Удаляем временный файл
	if err := os.Remove(tempFile); err != nil {
		return fmt.Errorf("не удалось удалить временный файл при проверке %s: %v", value, err)
	}

	return nil
}
