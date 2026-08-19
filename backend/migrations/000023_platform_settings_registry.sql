-- platform: настройки продукта и кэш внешних реестров
-- Пункты ТЗ: 4.2.1, 4.2.12 (проверка по ЕГРЮЛ и справочнику БИК ЦБ РФ)

-- ============================================================
-- Настройки
-- ============================================================
-- Одна таблица «ключ — значение» вместо отдельной таблицы под каждый вид
-- настроек: состав будет меняться часто, а миграция на каждое новое поле —
-- лишняя работа. Группировка по вкладкам делается через category,
-- маскирование в интерфейсе — через is_secret.

CREATE TABLE platform.settings (
    key          VARCHAR(100) PRIMARY KEY,
    value        TEXT,
    category     VARCHAR(50) NOT NULL,        -- 'keys', 'limits', 'email', …
    label        VARCHAR(200) NOT NULL,       -- подпись поля в интерфейсе
    description  TEXT,                        -- подсказка под полем
    value_type   VARCHAR(20) NOT NULL DEFAULT 'string',  -- string | bool | int
    is_secret    BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order   INT NOT NULL DEFAULT 100,
    updated_by   UUID REFERENCES platform.operators(id),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_settings_category ON platform.settings(category, sort_order);

COMMENT ON TABLE platform.settings IS
    'Настройки продукта. Заполняются оператором платформы через раздел «Настройки».';
COMMENT ON COLUMN platform.settings.is_secret IS
    'Значение не возвращается наружу: API отдаёт только признак заполненности и последние символы.';
COMMENT ON COLUMN platform.settings.value_type IS
    'Тип значения для отрисовки поля: string — текст, bool — переключатель, int — число.';

-- Триггер updated_at
CREATE TRIGGER trg_settings_updated_at
    BEFORE UPDATE ON platform.settings
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

-- ============================================================
-- Предопределённые настройки
-- ============================================================
-- Строки создаются пустыми: значения вводит оператор. Так интерфейс знает
-- состав полей, их подписи и порядок, не имея их в коде фронта.

INSERT INTO platform.settings (key, value, category, label, description, value_type, is_secret, sort_order)
VALUES
    ('dadata.token', NULL, 'keys', 'DaData: API-ключ',
     'Ключ сервиса dadata.ru. Используется для проверки организации по ИНН (ЕГРЮЛ) и банка по БИК (справочник ЦБ РФ). Бесплатный тариф — до 10 000 запросов в сутки.',
     'string', TRUE, 10),

    ('dadata.enabled', 'false', 'keys', 'DaData: включить проверку',
     'Пока выключено, поля организации и банка заполняются вручную, автоматическая проверка не выполняется.',
     'bool', FALSE, 20),

    ('registry.cache_days', '7', 'keys', 'Срок хранения кэша реестров, дней',
     'Повторный запрос по тому же ИНН или БИК в течение этого срока берётся из кэша и не расходует лимит внешнего сервиса.',
     'int', FALSE, 30),

    ('registry.block_inactive', 'true', 'keys', 'Запрещать регистрацию неактивных организаций',
     'Если организация в ЕГРЮЛ ликвидирована, банкротится или реорганизуется, регистрация предприятия отклоняется.',
     'bool', FALSE, 40)
ON CONFLICT (key) DO NOTHING;

-- ============================================================
-- Кэш ответов внешних реестров
-- ============================================================

CREATE TABLE platform.registry_cache (
    id          BIGSERIAL PRIMARY KEY,
    source      VARCHAR(30) NOT NULL,        -- 'dadata'
    kind        VARCHAR(20) NOT NULL,        -- 'party' | 'bank'
    query       VARCHAR(100) NOT NULL,       -- ИНН или БИК
    payload     JSONB NOT NULL,              -- нормализованный ответ
    found       BOOLEAN NOT NULL DEFAULT TRUE,
    fetched_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_registry_cache UNIQUE (source, kind, query)
);

CREATE INDEX idx_registry_cache_fetched ON platform.registry_cache(fetched_at);

COMMENT ON TABLE platform.registry_cache IS
    'Кэш ответов ЕГРЮЛ и справочника БИК. Бережёт суточный лимит внешнего сервиса и ускоряет повторный ввод.';
COMMENT ON COLUMN platform.registry_cache.found IS
    'FALSE кэширует и отрицательный результат: повторный ввод несуществующего ИНН не должен ходить наружу.';
