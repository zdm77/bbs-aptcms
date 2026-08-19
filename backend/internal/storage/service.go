// Package storage предоставляет сервис хранения файлов.
package storage

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
)

// StorageService предоставляет сервис для работы с файлами
type StorageService struct {
	provider Provider
}

// NewStorageService создает новый сервис хранения
func NewStorageService(provider Provider) *StorageService {
	return &StorageService{
		provider: provider,
	}
}

// SaveFile сохраняет файл в хранилище
func (s *StorageService) SaveFile(ctx context.Context, key string, data []byte) error {
	return s.provider.Save(ctx, key, data)
}

// OpenFile открывает файл для чтения
func (s *StorageService) OpenFile(ctx context.Context, key string) (io.ReadCloser, error) {
	return s.provider.Open(ctx, key)
}

// DeleteFile удаляет файл
func (s *StorageService) DeleteFile(ctx context.Context, key string) error {
	return s.provider.Delete(ctx, key)
}

// FileExists проверяет существование файла
func (s *StorageService) FileExists(ctx context.Context, key string) (bool, error) {
	return s.provider.Exists(ctx, key)
}

// GetRoot возвращает корневой каталог хранилища
func (s *StorageService) GetRoot() string {
	return s.provider.Root()
}

// ValidateFileType проверяет, является ли файл допустимым (например, PDF)
func ValidateFileType(filename string, data []byte) error {
	// Проверяем по расширению
	ext := filepath.Ext(filename)
	if ext != ".pdf" {
		return fmt.Errorf("недопустимый тип файла: %s", ext)
	}

	// Проверяем заголовок PDF
	if len(data) < 4 {
		return fmt.Errorf("файл слишком мал для PDF")
	}

	// Проверяем, начинается ли файл с "%PDF"
	if string(data[:4]) != "%PDF" {
		return fmt.Errorf("файл не является PDF")
	}

	return nil
}

// ValidateFileSize проверяет, не превышает ли файл максимальный размер (20 МБ)
func ValidateFileSize(size int64) error {
	const maxSize = 20 * 1024 * 1024 // 20 МБ
	if size > maxSize {
		return fmt.Errorf("размер файла превышает допустимый лимит (20 МБ)")
	}
	return nil
}