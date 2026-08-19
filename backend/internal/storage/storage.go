// Package storage предоставляет интерфейс для хранения файлов.
// Используется для хранения файлов предприятий (документы, инструкции и т.д.).
package storage

import (
	"context"
	"io"
)

// Provider определяет интерфейс провайдера хранения файлов.
type Provider interface {
	// Save сохраняет данные по заданному ключу.
	// Ключ формируется как <enterprise_id>/<category>/<uuid>.<ext>
	Save(ctx context.Context, key string, data []byte) error
	
	// Open открывает файл для чтения по ключу.
	// Возвращает io.ReadCloser и путь к файлу.
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	
	// Delete удаляет файл по ключу.
	Delete(ctx context.Context, key string) error

	// DeleteDir recursively removes the directory (and all its contents) by key.
	// Used to fully purge all files of an enterprise in one call.
	DeleteDir(ctx context.Context, key string) error
	
	// Exists проверяет существование файла по ключу.
	Exists(ctx context.Context, key string) (bool, error)
	
	// Root возвращает корневой каталог хранения (для внутреннего использования).
	Root() string
}