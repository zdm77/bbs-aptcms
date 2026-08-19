package registry

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"bbs-aptcms/backend/internal/settings"
)

// Ошибки домена.
var (
	ErrDisabled         = errors.New("автоматическая проверка реквизитов не настроена")
	ErrBadToken         = errors.New("ключ внешнего сервиса не принят — проверьте его в разделе «Настройки»")
	ErrQuotaOrForbidden = errors.New("внешний сервис отклонил запрос: возможно, исчерпан суточный лимит")
	ErrRateLimited      = errors.New("слишком много запросов, повторите через минуту")
	ErrInvalidINN       = errors.New("ИНН должен состоять из 10 или 12 цифр")
	ErrInvalidBIC       = errors.New("БИК должен состоять из 9 цифр")
	ErrNotFound         = errors.New("организация не найдена в ЕГРЮЛ")
	ErrBankNotFound     = errors.New("банк не найден в справочнике БИК ЦБ РФ")
	ErrEmptySuggestion  = errors.New("для подбора введите минимум 3 символа")
)

// cacheScheme — версия схемы кэша. Увеличивайте при изменении формата
// сохраняемых объектов, чтобы устаревшие строки больше не считывались.
const cacheScheme = "v2"

var (
	reINN = regexp.MustCompile(`^\d{10}$|^\d{12}$`)
	reBIC = regexp.MustCompile(`^\d{9}$`)
)

// Service выполняет проверку реквизитов с кэшированием.
type Service struct {
	db       *sql.DB
	settings *settings.Repository
	client   *client
	limiter  *ipLimiter
	// Отдельный лимитер для подсказок по наименованию: подбор идёт почти на
	// каждую уже введённую букву и тратил бы лимит одиночных проверок.
	suggestLimiter *ipLimiter
}

// NewService создаёт Service.
func NewService(db *sql.DB, s *settings.Repository) *Service {
	return &Service{
		db:       db,
		settings: s,
		client:   newClient(),
		// Эндпоинты публичные (форма регистрации вызывается до входа),
		// поэтому ограничиваем частоту по адресу источника.
		limiter: newIPLimiter(20, time.Minute),
		// Подсказки по наименованию дебounced на фронте, поэтому порог выше.
		suggestLimiter: newIPLimiter(120, time.Minute),
	}
}

// Enabled сообщает, настроена ли проверка.
func (s *Service) Enabled(ctx context.Context) bool {
	if !s.settings.GetBool(ctx, settings.KeyDadataEnabled, false) {
		return false
	}
	token, _ := s.settings.Get(ctx, settings.KeyDadataToken)
	return token != ""
}

// BlockInactive сообщает, отклонять ли регистрацию неактивных организаций.
func (s *Service) BlockInactive(ctx context.Context) bool {
	return s.settings.GetBool(ctx, settings.KeyRegistryBlockClosed, true)
}

// LookupParty находит организацию по ИНН.
func (s *Service) LookupParty(ctx context.Context, inn, clientIP string) (*Party, error) {
	if !reINN.MatchString(inn) {
		return nil, ErrInvalidINN
	}

	var cached Party
	hit, found, err := s.fromCache(ctx, "party", inn, &cached)
	if err != nil {
		return nil, err
	}
	if hit {
		if !found {
			return nil, ErrNotFound
		}
		return &cached, nil
	}

	token, err := s.token(ctx)
	if err != nil {
		return nil, err
	}
	if !s.limiter.allow(clientIP) {
		return nil, ErrRateLimited
	}

	party, err := s.client.findParty(ctx, token, inn)
	if err != nil {
		return nil, err
	}
	if party == nil {
		_ = s.toCache(ctx, "party", inn, nil, false)
		return nil, ErrNotFound
	}

	// findById/party не всегда возвращает названия в okveds (часто пусто).
	// Дозапрашиваем наименование по коду в справочнике ОКВЭД2 и кэшируем его.
	if party.OKVEDName == "" && party.OKVED != "" {
		if name, nerr := s.resolveOKVEDName(ctx, token, party.OKVED); nerr == nil {
			party.OKVEDName = name
		}
	}

	_ = s.toCache(ctx, "party", inn, party, true)
	return party, nil
}

// resolveOKVEDName возвращает название вида деятельности по коду ОКВЭД2.
// Сначала смотрит кэш по коду, при отсутствии обращается к справочнику и
// запоминает результат. Сбой вспомогательного запроса не блокирует проверку.
func (s *Service) resolveOKVEDName(ctx context.Context, token, code string) (string, error) {
	var name string
	hit, found, err := s.fromCache(ctx, "okved", code, &name)
	if err == nil && hit {
		if !found {
			return "", nil
		}
		return name, nil
	}

	name, err = s.client.findOKVEDName(ctx, token, code)
	if err != nil {
		return "", err
	}
	_ = s.toCache(ctx, "okved", code, name, name != "")
	return name, nil
}

// LookupBank находит банк по БИК.
func (s *Service) LookupBank(ctx context.Context, bic, clientIP string) (*Bank, error) {
	if !reBIC.MatchString(bic) {
		return nil, ErrInvalidBIC
	}

	var cached Bank
	hit, found, err := s.fromCache(ctx, "bank", bic, &cached)
	if err != nil {
		return nil, err
	}
	if hit {
		if !found {
			return nil, ErrBankNotFound
		}
		return &cached, nil
	}

	token, err := s.token(ctx)
	if err != nil {
		return nil, err
	}
	if !s.limiter.allow(clientIP) {
		return nil, ErrRateLimited
	}

	bank, err := s.client.findBank(ctx, token, bic)
	if err != nil {
		return nil, err
	}
	if bank == nil {
		_ = s.toCache(ctx, "bank", bic, nil, false)
		return nil, ErrBankNotFound
	}

	_ = s.toCache(ctx, "bank", bic, bank, true)
	return bank, nil
}

// SuggestParty подбирает организации по наименованию.
func (s *Service) SuggestParty(ctx context.Context, query, clientIP string) ([]PartySuggestion, error) {
	query = strings.TrimSpace(query)
	if utf8.RuneCountInString(query) < 3 {
		return nil, ErrEmptySuggestion
	}

	token, err := s.token(ctx)
	if err != nil {
		return nil, err
	}
	if !s.suggestLimiter.allow(clientIP) {
		return nil, ErrRateLimited
	}

	return s.client.suggestParty(ctx, token, query)
}

// SuggestBank подбирает банки по наименованию.
func (s *Service) SuggestBank(ctx context.Context, query, clientIP string) ([]BankSuggestion, error) {
	query = strings.TrimSpace(query)
	if utf8.RuneCountInString(query) < 3 {
		return nil, ErrEmptySuggestion
	}

	token, err := s.token(ctx)
	if err != nil {
		return nil, err
	}
	if !s.suggestLimiter.allow(clientIP) {
		return nil, ErrRateLimited
	}

	return s.client.suggestBank(ctx, token, query)
}

func (s *Service) token(ctx context.Context) (string, error) {
	if !s.settings.GetBool(ctx, settings.KeyDadataEnabled, false) {
		return "", ErrDisabled
	}
	token, err := s.settings.Get(ctx, settings.KeyDadataToken)
	if err != nil {
		return "", err
	}
	if token == "" {
		return "", ErrDisabled
	}
	return token, nil
}

// fromCache читает ответ из кэша. hit — запись найдена и не устарела,
// found — организация или банк существуют.
func (s *Service) fromCache(ctx context.Context, kind, query string, out any) (hit, found bool, err error) {
	if s.db == nil {
		return false, false, nil
	}

	days := s.settings.GetInt(ctx, settings.KeyRegistryCacheDays, 7)
	if days <= 0 {
		return false, false, nil
	}

	var payload []byte
	var cachedFound bool
	key := cacheScheme + ":" + query
	qstr := `SELECT payload, found FROM platform.registry_cache
	      WHERE source = 'dadata' AND kind = $1 AND query = $2
	        AND fetched_at > NOW() - ($3 || ' days')::interval`
	err = s.db.QueryRowContext(ctx, qstr, kind, key, days).Scan(&payload, &cachedFound)
	if err == sql.ErrNoRows {
		return false, false, nil
	}
	if err != nil {
		// Сбой кэша не должен ломать проверку — идём во внешний сервис.
		return false, false, nil
	}
	if !cachedFound {
		return true, false, nil
	}
	if err := json.Unmarshal(payload, out); err != nil {
		return false, false, nil
	}
	return true, true, nil
}

func (s *Service) toCache(ctx context.Context, kind, query string, value any, found bool) error {
	if s.db == nil {
		return nil
	}
	payload := []byte("{}")
	if value != nil {
		b, err := json.Marshal(value)
		if err != nil {
			return err
		}
		payload = b
	}

	q := `INSERT INTO platform.registry_cache (source, kind, query, payload, found, fetched_at)
	      VALUES ('dadata', $1, $2, $3::jsonb, $4, NOW())
	      ON CONFLICT (source, kind, query)
	      DO UPDATE SET payload = EXCLUDED.payload, found = EXCLUDED.found,
	                    fetched_at = NOW()`
	_, err := s.db.ExecContext(ctx, q, kind, cacheScheme+":"+query, payload, found)
	if err != nil {
		return fmt.Errorf("toCache: %w", err)
	}
	return nil
}

// ─────────────────────────────────────────────────────────────────────────
// Ограничение частоты по адресу источника
// ─────────────────────────────────────────────────────────────────────────

type ipLimiter struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	limit  int
	window time.Duration
}

func newIPLimiter(limit int, window time.Duration) *ipLimiter {
	return &ipLimiter{hits: make(map[string][]time.Time), limit: limit, window: window}
}

// allow разрешает обращение, если за окно с адреса пришло меньше limit запросов.
func (l *ipLimiter) allow(ip string) bool {
	if ip == "" {
		return true
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-l.window)

	kept := l.hits[ip][:0]
	for _, t := range l.hits[ip] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}

	if len(kept) >= l.limit {
		l.hits[ip] = kept
		return false
	}

	l.hits[ip] = append(kept, now)

	// Периодическая уборка, чтобы карта не росла бесконечно.
	if len(l.hits) > 10000 {
		for k, v := range l.hits {
			if len(v) == 0 || v[len(v)-1].Before(cutoff) {
				delete(l.hits, k)
			}
		}
	}
	return true
}
