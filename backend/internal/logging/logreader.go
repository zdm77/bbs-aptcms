package logging

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"bbs-aptcms/backend/internal/settings"
)

// DayFile — дневной файл журнала (server-YYYY-MM-DD.log) для списка дней.
type DayFile struct {
	Date     string `json:"date"`     // YYYY-MM-DD
	FileName string `json:"fileName"` // server-YYYY-MM-DD.log
	Size     int64  `json:"size"`
	Lines    int    `json:"lines"`
}

// Entry — одна распарсенная строка журнала.
type Entry struct {
	Time  string         `json:"time"`  // метка времени из записи
	Level string         `json:"level"` // DEBUG|INFO|WARN|ERROR (исходный вид)
	Msg   string         `json:"msg"`
	Attrs map[string]any `json:"attrs,omitempty"` // остальные поля записи
}

// LogDir возвращает каталог журнала: из настройки logging.path либо по
// умолчанию. Функция только читает путь и не открывает файлы.
func LogDir(ctx context.Context, repo *settings.Repository) string {
	dir := defaultLogDir()
	if repo != nil {
		if p, err := repo.Get(ctx, settings.KeyLogPath); err == nil && p != "" {
			dir = p
		}
	}
	return dir
}

// listDayFiles возвращает дневные файлы журнала с датой из имени файла.
// Отсортированы по убыванию (свежие дни первыми).
func listDayFiles(dir string) ([]DayFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		// Каталог журнала может ещё не существовать — это не ошибка.
		if os.IsNotExist(err) {
			return []DayFile{}, nil
		}
		return nil, err
	}

	files := make([]DayFile, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "server-") ||
			!strings.HasSuffix(e.Name(), ".log") {
			continue
		}
		date := strings.TrimSuffix(strings.TrimPrefix(e.Name(), "server-"), ".log")
		if _, err := time.Parse("2006-01-02", date); err != nil {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, DayFile{
			Date:     date,
			FileName: e.Name(),
			Size:     info.Size(),
		})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Date > files[j].Date })
	return files, nil
}

// ListDays возвращает список доступных дневных файлов журнала.
func ListDays(ctx context.Context, repo *settings.Repository) ([]DayFile, error) {
	dir := LogDir(ctx, repo)
	files, err := listDayFiles(dir)
	if err != nil {
		return nil, err
	}
	// Подсчитываем строки лениво — только для запрошенных файлов.
	for i := range files {
		files[i].Lines = countLines(filepath.Join(dir, files[i].FileName))
	}
	return files, nil
}

// countLines считает строки файла быстро (без парсинга).
func countLines(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	n := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 8*1024*1024)
	for sc.Scan() {
		n++
	}
	return n
}

// readDayRaw читает файл дня и возвращает время существования файла и
// количество строк; сами разобранные записи возвращаются в файле в хронологии.
func readDayRaw(dir, date string) ([]Entry, error) {
	path := filepath.Join(dir, "server-"+date+".log")
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []Entry{}, nil
		}
		return nil, err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)

	var entries []Entry
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		e := parseLogLine(line)
		if e != nil {
			entries = append(entries, *e)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("чтение журнала %s: %w", date, err)
	}
	return entries, nil
}

// parseLogLine разбирает JSON-строку slog-журнала в Entry. Не-JSON строки
// (например, следы стандартного package log) превращаются в запись без
// меток времени и структуры.
func parseLogLine(line string) *Entry {
	var raw map[string]any
	if err := json.Unmarshal([]byte(line), &raw); err != nil {
		return &Entry{Msg: line}
	}

	timeStr, _ := raw["time"].(string)
	level, _ := raw["level"].(string)
	msg, _ := raw["msg"].(string)
	if level == "" {
		level = "INFO"
	}
	// Прочие поля записи уходят в атрибуты (time/level/msg — служебные).
	attrs := make(map[string]any, len(raw))
	for k, v := range raw {
		if k == "time" || k == "level" || k == "msg" {
			continue
		}
		attrs[k] = v
	}
	return &Entry{
		Time:  timeStr,
		Level: level,
		Msg:   msg,
		Attrs: attrs,
	}
}

// ReadDay возвращает записи за указанный день с фильтром по уровню
// (пустой — без фильтра) и пагинацией. Возвращает записи и общее число
// записей, соответствующих фильтру.
func ReadDay(ctx context.Context, repo *settings.Repository, date, level string, offset, limit int) ([]Entry, int, error) {
	dir := LogDir(ctx, repo)

	filter := strings.ToLower(strings.TrimSpace(level))
	entries, err := readDayRaw(dir, date)
	if err != nil {
		return nil, 0, err
	}

	// Фильтруем по уровню (slgo пишет уровни заглавными: DEBUG|INFO|WARN|ERROR).
	if filter != "" {
		filtered := entries[:0]
		for _, e := range entries {
			if strings.EqualFold(e.Level, filter) {
				filtered = append(filtered, e)
			}
		}
		entries = filtered
	}

	total := len(entries)

	// Новейшие записи дня показываем вверху таблицы.
	reversed := make([]Entry, len(entries))
	for i, e := range entries {
		reversed[len(entries)-1-i] = e
	}

	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 500
	}
	if offset > len(reversed) {
		offset = len(reversed)
	}
	end := offset + limit
	if end > len(reversed) {
		end = len(reversed)
	}
	return reversed[offset:end], total, nil
}