// Package settings хранит настройки продукта (таблица platform.settings).
//
// Выделен в отдельный пакет, потому что нужен двум потребителям:
// platform (администрирование, правка значений) и registry (чтение ключа
// внешнего сервиса). Общий пакет исключает циклический импорт.
package settings

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"
)

// Известные ключи.
const (
	KeyDadataToken         = "dadata.token"
	KeyDadataEnabled       = "dadata.enabled"
	KeyRegistryCacheDays   = "registry.cache_days"
	KeyRegistryBlockClosed = "registry.block_inactive"
	KeyStorageRoot         = "storage.root"

	// KeyLogLevel — уровень журналирования сервера (debug|info|warn|error).
	KeyLogLevel = "logging.level"
	// KeyLogPath — каталог файлов журнала сервера.
	KeyLogPath = "logging.path"

	// Ключи для настроек биллинга
	KeyBillingSupplierName     = "billing.supplier.name"
	KeyBillingSupplierINN      = "billing.supplier.inn"
	KeyBillingSupplierKPP      = "billing.supplier.kpp"
	KeyBillingSupplierBankName = "billing.supplier.bank_name"
	KeyBillingSupplierBIK      = "billing.supplier.bik"
	KeyBillingSupplierAccount  = "billing.supplier.account"
	KeyBillingSupplierCorrAcc  = "billing.supplier.corr_account"
	KeyBillingSupplierVAT      = "billing.supplier.vat"
)

// Item — настройка в том виде, в каком она отдаётся администратору.
// Value для секретных настроек не заполняется никогда.
type Item struct {
	Key         string    `json:"key"`
	Value       string    `json:"value"`
	Category    string    `json:"category"`
	Label       string    `json:"label"`
	Description string    `json:"description,omitempty"`
	ValueType   string    `json:"valueType"`
	IsSecret    bool      `json:"isSecret"`
	IsSet       bool      `json:"isSet"`
	Hint        string    `json:"hint,omitempty"` // последние символы секрета
	SortOrder   int       `json:"sortOrder"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Options     []string  `json:"options,omitempty"` // для value_type="select"
}

// selectOptions — допустимые значения для настроек типа select.
var selectOptions = map[string][]string{
	KeyLogLevel: {"debug", "info", "warn", "error"},
}

// Repository предоставляет доступ к настройкам.
type Repository struct {
	db *sql.DB
}

// NewRepository создаёт Repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// List возвращает настройки категории для интерфейса администратора.
// Значения секретных настроек заменяются признаком заполненности и подсказкой.
func (r *Repository) List(ctx context.Context, category string) ([]Item, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}

	q := `SELECT key, COALESCE(value,''), category, label, COALESCE(description,''),
	        value_type, is_secret, sort_order, updated_at
	      FROM platform.settings
	      WHERE ($1 = '' OR category = $1)
	      ORDER BY category, sort_order, key`

	rows, err := r.db.QueryContext(ctx, q, category)
	if err != nil {
		return nil, fmt.Errorf("List settings: %w", err)
	}
	defer rows.Close()

	items := make([]Item, 0)
	for rows.Next() {
		var it Item
		var raw string
		if err := rows.Scan(&it.Key, &raw, &it.Category, &it.Label, &it.Description,
			&it.ValueType, &it.IsSecret, &it.SortOrder, &it.UpdatedAt); err != nil {
			return nil, fmt.Errorf("List settings scan: %w", err)
		}
		it.IsSet = raw != ""
		if it.ValueType == "select" {
			it.Options = selectOptions[it.Key]
		}
		if it.IsSecret {
			// Наружу секрет не выходит — только хвост, чтобы отличить
			// один заведённый ключ от другого.
			if len(raw) > 4 {
				it.Hint = "…" + raw[len(raw)-4:]
			}
		} else {
			it.Value = raw
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// Get возвращает значение настройки. Пустая строка, если не заполнена.
func (r *Repository) Get(ctx context.Context, key string) (string, error) {
	if r.db == nil {
		return "", fmt.Errorf("БД не инициализирована")
	}
	var v sql.NullString
	err := r.db.QueryRowContext(ctx,
		`SELECT value FROM platform.settings WHERE key = $1`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("Get setting %s: %w", key, err)
	}
	return v.String, nil
}

// GetBool возвращает булеву настройку.
func (r *Repository) GetBool(ctx context.Context, key string, def bool) bool {
	v, err := r.Get(ctx, key)
	if err != nil || v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

// GetInt возвращает числовую настройку.
func (r *Repository) GetInt(ctx context.Context, key string, def int) int {
	v, err := r.Get(ctx, key)
	if err != nil || v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// Set сохраняет значение настройки.
// Пустая строка для секретной настройки означает «не менять» — иначе
// интерфейс, который не получает секрет обратно, затирал бы его при
// каждом сохранении формы.
func (r *Repository) Set(ctx context.Context, key, value, operatorID string) error {
	if r.db == nil {
		return fmt.Errorf("БД не инициализирована")
	}

	q := `UPDATE platform.settings
	      SET value = CASE
	            WHEN is_secret AND $2 = '' THEN value
	            ELSE NULLIF($2, '')
	          END,
	          updated_by = NULLIF($3,'')::uuid
	      WHERE key = $1`
	res, err := r.db.ExecContext(ctx, q, key, value, operatorID)
	if err != nil {
		return fmt.Errorf("Set setting %s: %w", key, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("настройка %s не найдена", key)
	}
	return nil
}

// Clear очищает значение настройки (для секретов — явное удаление).
func (r *Repository) Clear(ctx context.Context, key, operatorID string) error {
	if r.db == nil {
		return fmt.Errorf("БД не инициализирована")
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE platform.settings SET value = NULL, updated_by = NULLIF($2,'')::uuid WHERE key = $1`,
		key, operatorID)
	if err != nil {
		return fmt.Errorf("Clear setting %s: %w", key, err)
	}
	return nil
}
