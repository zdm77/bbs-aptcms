// Package logging — централизованное журналирование на основе log/slog.
//
// Обеспечивает:
//   - единый логер с настраиваемым уровнем (debug|info|warn|error);
//   - фильтрацию ВСЕГО журнала по выбранному уровню, включая существующие
//     вызовы стандартного пакета log (они перенаправляются в канал INFO);
//   - чтение уровня и пути из настроек платформы (platform.settings) с
//     применением без перезапуска сервера: при старте, по хуку из админки
//     и фоном (reconcile);
//   - запись в файл с дневной ротацией (server-YYYY-MM-DD.log, хранение
//     KeepDays дней); на stderr пишется только WARN/ERROR текстовым форматом.
//
// По умолчанию пишется только error. Основной поток — JSON в файл.
package logging

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"bbs-aptcms/backend/internal/settings"
)

// DefaultLevel — уровень журналирования по умолчанию (только ошибки).
const DefaultLevel = "error"

// KeepDays — срок хранения дневных файлов журнала.
const KeepDays = 7

var (
	subLogger *slog.Logger // активный логер
	levelVar  slog.LevelVar
	current   = DefaultLevel // последнее применённое значение уровня

	rotWriter *rotatingLogWriter
	cfgMu     sync.Mutex // защищает Configure/смену ротирующего writer
)

// Init создаёт запасной логер на stderr (только WARN/ERROR, текст) и
// перенаправляет стандартный пакет log в канал INFO, чтобы существующие
// log.Printf фильтровались выбранным уровнем. Вызывается в начале main() до
// чтения настроек; файловый вывод включается вызовом Configure.
func Init() {
	buildLogger(nil)
}

// buildLogger собирает текущий логер. При file!=nil — multi (stderr WARN/ERROR
// + файл JSON), иначе только stderr. Выставляет slog.SetDefault и мост log.
func buildLogger(file *rotatingLogWriter) {
	stderr := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})
	if file == nil {
		subLogger = slog.New(stderr)
	} else {
		fileHandler := slog.NewJSONHandler(file, &slog.HandlerOptions{Level: &levelVar})
		subLogger = slog.New(slog.NewMultiHandler(fileHandler, stderr))
	}
	slog.SetDefault(subLogger)

	log.SetFlags(0)
	log.SetOutput(logWriter{})
}

// logWriter перенаправляет байты стандартного log в slog на уровне INFO.
type logWriter struct{}

func (logWriter) Write(p []byte) (int, error) {
	if subLogger == nil {
		return len(p), nil
	}
	subLogger.Log(context.Background(), slog.LevelInfo, strings.TrimSuffix(string(p), "\n"))
	return len(p), nil
}

// Levels — допустимые значения уровня журналирования.
var Levels = []string{"debug", "info", "warn", "error"}

// knownLevels сопоставляет строковое значение с уровнем slog.
var knownLevels = map[string]slog.Level{
	"debug": slog.LevelDebug,
	"info":  slog.LevelInfo,
	"warn":  slog.LevelWarn,
	"error": slog.LevelError,
}

// ValidLevel проверяет, что значение является допустимым уровнем лога.
func ValidLevel(s string) bool {
	_, ok := knownLevels[strings.ToLower(strings.TrimSpace(s))]
	return ok
}

// SetLevel немедленно меняет текущий уровень журналирования.
// Неверное значение возвращает ошибку и не изменяет уровень.
func SetLevel(s string) error {
	norm := strings.ToLower(strings.TrimSpace(s))
	lvl, ok := knownLevels[norm]
	if !ok {
		return &InvalidLevelError{s}
	}
	levelVar.Set(lvl)
	current = norm
	return nil
}

// Level возвращает текущий уровень журналирования.
func Level() string {
	return current
}

// InvalidLevelError — ошибка недопустимого уровня журналирования.
type InvalidLevelError struct{ Value string }

func (e *InvalidLevelError) Error() string {
	return "недопустимый уровень журналирования: " + e.Value +
		" (ожидается debug|info|warn|error)"
}

// defaultLogDir возвращает каталог журнала по умолчанию (~/BBS-APTCMS/log).
func defaultLogDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		if wd, werr := os.Getwd(); werr == nil {
			return filepath.Join(wd, "BBS-APTCMS", "log")
		}
		return "BBS-APTCMS/log"
	}
	return filepath.Join(home, "BBS-APTCMS", "log")
}

// Configure читает logging.path и logging.level из платформенных настроек и
// пересобирает логер: файловый вывод (JSON) по выбранному уровню + stderr
// WARN/ERROR. Пустой путь — каталог по умолчанию. Вызывается после получения
// пула БД и периодически из ReconcileLoop. Безопасен для повторного вызова:
// при неизменном каталоге файл журнала не переоткрывается.
func Configure(ctx context.Context, repo *settings.Repository) {
	cfgMu.Lock()
	defer cfgMu.Unlock()

	dir := defaultLogDir()
	if repo != nil {
		if p, err := repo.Get(ctx, settings.KeyLogPath); err == nil && p != "" {
			dir = p
		}
	}

	// При смене каталога закрываем старый файл и открываем новый.
	if rotWriter == nil || rotWriter.dir != dir {
		if rotWriter != nil {
			rotWriter.Close()
		}
		rotWriter = &rotatingLogWriter{dir: dir, keepDays: KeepDays}
	}

	buildLogger(rotWriter)
	_ = rotWriter.Cleanup()

	if repo != nil {
		if v, err := repo.Get(ctx, settings.KeyLogLevel); err == nil && v != "" {
			_ = SetLevel(v)
		}
	}
}

// ApplyFromSettings применяет уровень из настроек (без пересборки вывода).
// Используется хуком правки настроек в админке для мгновенного применения.
func ApplyFromSettings(ctx context.Context, repo *settings.Repository) {
	if repo == nil {
		return
	}
	v, err := repo.Get(ctx, settings.KeyLogLevel)
	if err != nil || v == "" {
		return
	}
	_ = SetLevel(v)
}

// ReconcileLoop периодически перечитывает уровень и путь журнала из настроек
// (покрывает недоступную при старте БД и правку настройки вне API), пересобирает
// логер при изменении и подчищает устаревшие дневные файлы. Завершается при
// отмене ctx.
func ReconcileLoop(ctx context.Context, repo *settings.Repository, interval time.Duration) {
	if repo == nil || interval <= 0 {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			Configure(ctx, repo)
		}
	}
}

// rotatingLogWriter пишет в файл, именованный по дню (server-YYYY-MM-DD.log).
// Файл дня создаётся лениво — при первой записи за сутки; старые файлы
// удаляются по Cleanup (дольше keepDays).
type rotatingLogWriter struct {
	mu       sync.Mutex
	dir      string
	keepDays int
	cur      *os.File
	curDate  string
}

// Write открывает/создаёт файл текущего дня и дописывает данные.
// Если с прошлой записи сменилась дата — закрывает старый файл и открывает новый.
func (w *rotatingLogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	date := time.Now().Format("2006-01-02")
	if w.cur == nil {
		w.rotate(date)
	} else if date != w.curDate {
		w.closeFile()
		w.rotate(date)
	}
	if w.cur == nil {
		return 0, fmt.Errorf("log: не удалось открыть файл журнала в %s", w.dir)
	}
	return w.cur.Write(p)
}

// rotate (lock held) создаёт каталог и открывает файл на append.
func (w *rotatingLogWriter) rotate(date string) {
	if err := os.MkdirAll(w.dir, 0o755); err != nil {
		return
	}
	name := filepath.Join(w.dir, "server-"+date+".log")
	f, err := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	w.cur = f
	w.curDate = date
}

// closeFile (lock held) закрывает текущий файл.
func (w *rotatingLogWriter) closeFile() {
	if w.cur != nil {
		_ = w.cur.Close()
		w.cur = nil
		w.curDate = ""
	}
}

// Cleanup удаляет дневные файлы сервера старше keepDays (по дате в имени).
func (w *rotatingLogWriter) Cleanup() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	entries, err := os.ReadDir(w.dir)
	if err != nil {
		return err
	}
	cutoff := time.Now()
	limit := cutoff.AddDate(0, 0, -w.keepDays)
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "server-") || !strings.HasSuffix(e.Name(), ".log") {
			continue
		}
		date := strings.TrimSuffix(strings.TrimPrefix(e.Name(), "server-"), ".log")
		t, err := time.Parse("2006-01-02", date)
		if err != nil {
			continue
		}
		if t.Before(limit) {
			_ = os.Remove(filepath.Join(w.dir, e.Name()))
		}
	}
	return nil
}

// Close закрывает текущий файл журнала.
func (w *rotatingLogWriter) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closeFile()
}
