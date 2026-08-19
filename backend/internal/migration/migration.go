// Package migration применяет SQL-миграции из каталога migrations/.
// При отсутствии подключения к БД — не падать, пропускать миграции.
// Без up/down — только up-миграции, порядок определяется именем файла.
//
// Ключ применённости — ПОЛНОЕ имя файла миграции (например
// "000005_enterprise_profile_tariffs.sql"), а не только числовой префикс.
// Колонка version сохранена для совместимости и удобства чтения.
package migration

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bbs-aptcms/backend/internal/config"
)

// migrationsDir — относительный путь к каталогу миграций от корня модуля.
const migrationsDir = "migrations"

// versionRegex — извлекает числовой префикс из имени файла (формат: 000001_name.sql).
var versionRegex = regexp.MustCompile(`^(\d+)_.+\.sql$`)

// migrationFile — одна миграция.
type migrationFile struct {
	version string // числовой префикс, для информации
	name    string // полное имя файла — ключ применённости
	content string
}

// Apply применяет неприменённые миграции.
// При отсутствии подключения к БД — возвращает nil (пропуск).
// При ошибке выполнения миграции — возвращает ошибку (остановка).
func Apply(cfg config.DatabaseConfig) error {
	pool, err := connect(cfg)
	if err != nil {
		log.Println("БД не доступна, миграции пропущены:", err)
		return nil
	}
	defer pool.Close()

	if err := createMigrationTable(pool); err != nil {
		return fmt.Errorf("создание таблицы миграций: %w", err)
	}

	files, err := readMigrations()
	if err != nil {
		return fmt.Errorf("чтение миграций: %w", err)
	}

	if err := checkDuplicates(files); err != nil {
		return err
	}

	// Проставляем имена уже применённым миграциям, записанным старой схемой
	// (когда ключом был только числовой префикс). Без этого все они
	// считались бы неприменёнными и запустились бы повторно.
	if err := backfillNames(pool, files); err != nil {
		return fmt.Errorf("миграция журнала миграций: %w", err)
	}

	for _, f := range files {
		if err := applyMigration(pool, f); err != nil {
			return fmt.Errorf("применение миграции %s: %w", f.name, err)
		}
	}

	return nil
}

// connect — устанавливает локальное подключение к БД.
func connect(cfg config.DatabaseConfig) (*sql.DB, error) {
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

// createMigrationTable — создаёт/обновляет таблицу schema_migrations.
// Идемпотентно приводит старую схему (PK по version) к новой (ключ по name).
func createMigrationTable(pool *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS schema_migrations (
			version    TEXT PRIMARY KEY,
			applied_at TIMESTAMP NOT NULL DEFAULT NOW()
		)`,
		// Полное имя файла — новый ключ.
		`ALTER TABLE schema_migrations ADD COLUMN IF NOT EXISTS name TEXT`,
		// Снимаем PK с version: теперь допустимы файлы с одинаковым префиксом.
		`ALTER TABLE schema_migrations DROP CONSTRAINT IF EXISTS schema_migrations_pkey`,
		`ALTER TABLE schema_migrations ALTER COLUMN version DROP NOT NULL`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uq_schema_migrations_name
			ON schema_migrations(name)`,
	}

	for _, s := range stmts {
		if _, err := pool.Exec(s); err != nil {
			return fmt.Errorf("подготовка schema_migrations: %w", err)
		}
	}

	// Запись о первой миграции (таблица уже создана выше — сам файл не нужен).
	_, err := pool.Exec(
		`INSERT INTO schema_migrations (version) 
		 SELECT $1 WHERE NOT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`,
		"000001")
	return err
}

// backfillNames — проставляет полное имя файла записям, сделанным старой схемой.
func backfillNames(pool *sql.DB, files []migrationFile) error {
	for _, f := range files {
		_, err := pool.Exec(
			`UPDATE schema_migrations SET name = $1
			 WHERE version = $2 AND name IS NULL`,
			f.name, f.version)
		if err != nil {
			return fmt.Errorf("backfill %s: %w", f.name, err)
		}
	}
	return nil
}

// checkDuplicates — защита от опечаток: два файла с одинаковым полным именем
// невозможны в одном каталоге, но одинаковый префикс стоит подсветить в логе.
func checkDuplicates(files []migrationFile) error {
	seen := make(map[string]string, len(files))
	for _, f := range files {
		if prev, ok := seen[f.version]; ok {
			log.Printf("ВНИМАНИЕ: префикс %s используется дважды: %s и %s — "+
				"порядок применения определяется полным именем файла",
				f.version, prev, f.name)
			continue
		}
		seen[f.version] = f.name
	}
	return nil
}

// readMigrations — читает все .sql файлы из каталога миграций, возвращает отсортированные.
func readMigrations() ([]migrationFile, error) {
	absDir, err := getMigrationDir()
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(absDir)
	if err != nil {
		return nil, fmt.Errorf("чтение каталога %s: %w", absDir, err)
	}

	var files []migrationFile

	for _, e := range entries {
		if e.IsDir() {
			continue
		}

		matches := versionRegex.FindStringSubmatch(e.Name())
		if matches == nil {
			continue
		}

		content, err := os.ReadFile(filepath.Join(absDir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("чтение файла %s: %w", e.Name(), err)
		}

		files = append(files, migrationFile{
			version: matches[1],
			name:    e.Name(),
			content: strings.TrimSpace(string(content)),
		})
	}

	// Сортировка по полному имени: для одинаковых префиксов порядок
	// становится детерминированным.
	sort.Slice(files, func(i, j int) bool {
		return files[i].name < files[j].name
	})

	return files, nil
}

// getMigrationDir — абсолютный путь к каталогу миграций.
func getMigrationDir() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("определение рабочей директории: %w", err)
	}

	return filepath.Join(wd, migrationsDir), nil
}

// applyMigration — применяет одну миграцию, если она ещё не применена.
func applyMigration(pool *sql.DB, f migrationFile) error {
	applied, err := isApplied(pool, f.name)
	if err != nil {
		return fmt.Errorf("проверка применённости: %w", err)
	}

	if applied {
		return nil
	}

	log.Printf("Применение миграции %s", f.name)

	if _, err = pool.Exec(f.content); err != nil {
		return fmt.Errorf("исполнение SQL: %w", err)
	}

	if err := recordMigration(pool, f); err != nil {
		return fmt.Errorf("запись версии: %w", err)
	}

	log.Printf("Миграция %s применена успешно", f.name)
	return nil
}

// isApplied — проверяет по полному имени файла, применена ли миграция.
func isApplied(pool *sql.DB, name string) (bool, error) {
	var count int
	err := pool.QueryRow(
		`SELECT COUNT(*) FROM schema_migrations WHERE name = $1`, name).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("проверка имени: %w", err)
	}
	return count > 0, nil
}

// recordMigration — записывает миграцию в журнал.
// Если сама миграция уже вставила запись — обновляем ей name.
func recordMigration(pool *sql.DB, f migrationFile) error {
	res, err := pool.Exec(
		`UPDATE schema_migrations SET name = $1
		 WHERE version = $2 AND name IS NULL`, f.name, f.version)
	if err != nil {
		return fmt.Errorf("обновление записи: %w", err)
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}

	_, err = pool.Exec(
		`INSERT INTO schema_migrations (version, name) VALUES ($1, $2)`,
		f.version, f.name)
	return err
}
