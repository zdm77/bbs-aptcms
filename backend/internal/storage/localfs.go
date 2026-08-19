// Package storage реализует локальное хранение файлов.
package storage

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"bbs-aptcms/backend/internal/settings"
)

// LocalFS реализует Provider для локального файлового хранилища.
type LocalFS struct {
	settingsRepo *settings.Repository
	defaultRoot  string
}

// NewLocalFS создаёт новый экземпляр LocalFS.
func NewLocalFS(settingsRepo *settings.Repository, defaultRoot string) *LocalFS {
	return &LocalFS{
		settingsRepo: settingsRepo,
		defaultRoot:  defaultRoot,
	}
}

// Save сохраняет данные по заданному ключу.
func (l *LocalFS) Save(ctx context.Context, key string, data []byte) error {
	// Проверяем ключ на безопасность
	if !isValidKey(key) {
		return fmt.Errorf("небезопасное имя файла: %s", key)
	}
	
	root, err := l.getCurrentRoot()
	if err != nil {
		return fmt.Errorf("ошибка получения корня: %w", err)
	}
	
	fullPath := filepath.Join(root, key)
	
	// Создаём директорию, если её нет
	dir := filepath.Dir(fullPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("ошибка создания директории: %w", err)
	}
	
	// Записываем файл
	if err := os.WriteFile(fullPath, data, 0o644); err != nil {
		return fmt.Errorf("ошибка записи файла: %w", err)
	}
	
	return nil
}

// Open открывает файл для чтения.
func (l *LocalFS) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	// Проверяем ключ на безопасность
	if !isValidKey(key) {
		return nil, fmt.Errorf("небезопасное имя файла: %s", key)
	}
	
	root, err := l.getCurrentRoot()
	if err != nil {
		return nil, fmt.Errorf("ошибка получения корня: %w", err)
	}
	
	fullPath := filepath.Join(root, key)
	
	file, err := os.Open(fullPath)
	if err != nil {
		return nil, fmt.Errorf("ошибка открытия файла: %w", err)
	}
	
	return file, nil
}

// Delete удаляет файл.
func (l *LocalFS) Delete(ctx context.Context, key string) error {
	// Проверяем ключ на безопасность
	if !isValidKey(key) {
		return fmt.Errorf("небезопасное имя файла: %s", key)
	}
	
	root, err := l.getCurrentRoot()
	if err != nil {
		return fmt.Errorf("ошибка получения корня: %w", err)
	}
	
	fullPath := filepath.Join(root, key)
	
	if err := os.Remove(fullPath); err != nil {
		return fmt.Errorf("ошибка удаления файла: %w", err)
	}
	
	return nil
}

// DeleteDir removes the directory identified by key (and all its contents).
// If the directory does not exist, it returns nil.
func (l *LocalFS) DeleteDir(ctx context.Context, key string) error {
	if !isValidKey(key) {
		return fmt.Errorf("unsafe directory key: %s", key)
	}

	root, err := l.getCurrentRoot()
	if err != nil {
		return fmt.Errorf("storage root error: %w", err)
	}

	fullPath := filepath.Join(root, key)
	if err := os.RemoveAll(fullPath); err != nil {
		return fmt.Errorf("remove directory error: %w", err)
	}

	return nil
}

// Exists проверяет существование файла.
func (l *LocalFS) Exists(ctx context.Context, key string) (bool, error) {
	// Проверяем ключ на безопасность
	if !isValidKey(key) {
		return false, fmt.Errorf("небезопасное имя файла: %s", key)
	}
	
	root, err := l.getCurrentRoot()
	if err != nil {
		return false, fmt.Errorf("ошибка получения корня: %w", err)
	}
	
	fullPath := filepath.Join(root, key)
	
	_, err = os.Stat(fullPath)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("ошибка проверки файла: %w", err)
	}
	
	return true, nil
}

// Root возвращает текущий корневой каталог.
func (l *LocalFS) Root() string {
	root, err := l.getCurrentRoot()
	if err != nil {
		// Если не удалось получить из настроек, возвращаем дефолтный
		return l.defaultRoot
	}
	return root
}

// getCurrentRoot получает текущий корневой каталог из настроек.
func (l *LocalFS) getCurrentRoot() (string, error) {
	ctx := context.Background()
	root, err := l.settingsRepo.Get(ctx, settings.KeyStorageRoot)
	if err != nil {
		return "", fmt.Errorf("ошибка получения настройки storage.root: %w", err)
	}
	
	if root == "" {
		return l.defaultRoot, nil
	}
	
	return root, nil
}

// isValidKey проверяет ключ на безопасность (не содержит .. и т.п.).
func isValidKey(key string) bool {
	// Проверяем, что путь не содержит относительных ссылок
	if strings.Contains(key, "..") {
		return false
	}

	// Проверяем, что путь не содержит недопустимых символов
	if strings.Contains(key, "|") || strings.Contains(key, "<") || strings.Contains(key, ">") {
		return false
	}

	// Проверяем, что путь нормализован. Ключи хранятся с '/' (как в БД),
	// поэтому приводим к формату ОС перед проверкой.
	cleanPath := filepath.Clean(filepath.FromSlash(key))
	return cleanPath == filepath.FromSlash(key)
}