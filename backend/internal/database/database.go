// Package database отвечает за подключение к базе данных.
// Предоставляет атомарную обёртку над пулом соединений (*sql.DB)
// с поддержкой graceful degradation (сервер работает без БД).
package database

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"sync/atomic"
	"time"
	"unsafe"

	_ "github.com/jackc/pgx/v5/stdlib" // регистрирует драйвер "pgx" для database/sql

	"bbs-aptcms/backend/internal/config"
)

// DB — атомарная обёртка над пулом соединений.
// Нулевое значение (не инициализированное через Init) безопасно:
// Pool() возвращает nil, Available() — false.
type DB struct {
	pool unsafe.Pointer // *sql.DB
}

// Init устанавливает соединение с PostgreSQL и настраивает пул.
// При ошибке возвращает её, не изменяя состояние обёртки.
func (d *DB) Init(cfg config.DatabaseConfig) error {
	pool, err := openPool(cfg)
	if err != nil {
		return err
	}

	atomic.StorePointer(&d.pool, unsafe.Pointer(pool))
	log.Printf("Подключение к БД установлено: %s@%s:%d/%s",
		cfg.User, cfg.Host, cfg.Port, cfg.DBName)
	return nil
}

// Reload создаёт новый пул по конфигурации и атомарно заменяет текущий.
// Старый пул не закрывается — вызывающий должен вызвать Close() для старого
// после завершения всех операций (retired-пул).
// Возвращает функцию для закрытия старого пула.
func (d *DB) Reload(cfg config.DatabaseConfig) (func(), error) {
	newPool, err := openPool(cfg)
	if err != nil {
		return nil, err
	}

	old := atomic.SwapPointer(&d.pool, unsafe.Pointer(newPool))
	oldPool := (*sql.DB)(old)

	closeOld := func() {
		if oldPool != nil {
			oldPool.Close()
		}
	}

	log.Printf("Пул БД пересоздан: %s@%s:%d/%s",
		cfg.User, cfg.Host, cfg.Port, cfg.DBName)
	return closeOld, nil
}

// Pool возвращает текущий пул соединений или nil, если БД не инициализирована.
func (d *DB) Pool() *sql.DB {
	p := atomic.LoadPointer(&d.pool)
	return (*sql.DB)(p)
}

// Available проверяет, доступна ли база данных (пул существует и пингуется).
func (d *DB) Available() bool {
	pool := d.Pool()
	if pool == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return pool.PingContext(ctx) == nil
}

// Tx начинает транзакцию. Возвращает ошибку, если пул не инициализирован.
func (d *DB) Tx(ctx context.Context) (*sql.Tx, error) {
	pool := d.Pool()
	if pool == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	return pool.BeginTx(ctx, nil)
}

// Close закрывает текущий пул соединений и сбрасывает указатель.
func (d *DB) Close() error {
	pool := d.Pool()
	if pool == nil {
		return nil
	}
	atomic.StorePointer(&d.pool, nil)
	return pool.Close()
}

// openPool создаёт и проверяет новый пул соединений.
func openPool(cfg config.DatabaseConfig) (*sql.DB, error) {
	pool, err := sql.Open("pgx", cfg.DSN())
	if err != nil {
		return nil, fmt.Errorf("не удалось открыть пул соединений: %w", err)
	}

	pool.SetMaxOpenConns(cfg.MaxOpenConns)
	pool.SetMaxIdleConns(cfg.MaxIdleConns)
	pool.SetConnMaxLifetime(cfg.ConnMaxLifetime.TimeDuration())
	pool.SetConnMaxIdleTime(cfg.ConnMaxIdleTime.TimeDuration())

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := pool.PingContext(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("не удалось подключиться к БД: %w", err)
	}

	return pool, nil
}

// ─────────────────────────────────────────────────────────────────────────
// Глобальный экземпляр БД (для обратной совместимости)
// ─────────────────────────────────────────────────────────────────────────

// defaultDB — глобальный экземпляр БД, используемый старым кодом.
var defaultDB DB

// Init устанавливает глобальное подключение к БД.
// Deprecated: используйте DB.Init().
func Init(cfg config.DatabaseConfig) error {
	return defaultDB.Init(cfg)
}

// // GetDB возвращает глобальный пул соединений.
// // Deprecated: используйте defaultDB.Pool().
// func GetDB() *sql.DB {
// 	return defaultDB.Pool()
// }

// // SetDB устанавливает глобальный пул соединений (для тестов).
// // Deprecated: используйте defaultDB.Init().
// func SetDB(pool *sql.DB) {
// 	atomic.StorePointer(&defaultDB.pool, unsafe.Pointer(pool))
// }

// Close закрывает глобальное подключение к БД.
// Deprecated: используйте defaultDB.Close().
func Close() error {
	return defaultDB.Close()
}

// Available проверяет доступность глобальной БД.
// Deprecated: используйте defaultDB.Available().
func Available() bool {
	return defaultDB.Available()
}
// DefaultDB возвращает указатель на глобальный экземпляр БД.
func DefaultDB() *DB {
	return &defaultDB
}
// ─────────────────────────────────────────────────────────────────────────
// TempPool — временный пул для проверки подключения
// ─────────────────────────────────────────────────────────────────────────

// TempPool — временный пул соединений для тестирования подключения.
// Используется в setup-эндпоинтах для проверки конфигурации без замены
// активного пула.
type TempPool = sql.DB

// OpenTempPool открывает временный пул для проверки конфигурации БД.
func OpenTempPool(cfg config.DatabaseConfig) (*TempPool, error) {
	pool, err := sql.Open("pgx", cfg.DSN())
	if err != nil {
		return nil, fmt.Errorf("открытие подключения: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := pool.PingContext(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping БД: %w", err)
	}

	return pool, nil
}
