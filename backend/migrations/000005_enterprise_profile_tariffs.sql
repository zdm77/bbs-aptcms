-- enterprise: Профиль предприятия и тарифные планы
-- Пункты ТЗ: 4.2.1 (регистрация, профиль, тарифы), 4.2.11 (биллинг)

-- ============================================================
-- Предприятия
-- ============================================================

CREATE TYPE enterprise.language AS ENUM ('ru', 'en');

CREATE TABLE enterprise.enterprises (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name                VARCHAR(500) NOT NULL,
    inn                 VARCHAR(12) NOT NULL UNIQUE,
    ogrn                VARCHAR(15),
    legal_address       TEXT,
    actual_address      TEXT,
    industry            VARCHAR(255),
    contact_person_name VARCHAR(300),
    contact_phone       VARCHAR(20),
    contact_email       VARCHAR(255),
    logo_url            TEXT,
    timezone            VARCHAR(50) NOT NULL DEFAULT 'Europe/Moscow',
    language            enterprise.language NOT NULL DEFAULT 'ru',
    registration_date   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    trial_ends_at       TIMESTAMPTZ,          -- NULL если не на пробном тарифе
    subscription_ends_at TIMESTAMPTZ,         -- Конец оплаченного периода
    read_only_until     TIMESTAMPTZ,          -- Режим read-only после неоплаты
    auto_renew          BOOLEAN NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_inn_format CHECK (inn ~ '^\d{10}$|^\d{12}$')
);

CREATE INDEX idx_enterprises_inn ON enterprise.enterprises(inn);

-- Триггер updated_at
CREATE TRIGGER trg_enterprises_updated_at
    BEFORE UPDATE ON enterprise.enterprises
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE enterprise.enterprises IS 'Профиль предприятия. Trial = 30 дней с registration_date (п. 4.2.1).';
COMMENT ON COLUMN enterprise.enterprises.trial_ends_at IS 'Конец пробного периода. NULL = предприятие на платном тарифе.';
COMMENT ON COLUMN enterprise.enterprises.read_only_until IS 'Если NOW() < read_only_until → доступ только на чтение (п. 4.2.13).';

-- ============================================================
-- Тарифные планы (справочник)
-- ============================================================

CREATE TABLE enterprise.tariffs (
    id                      UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name                    VARCHAR(100) NOT NULL,
    max_employees           INT NOT NULL,
    max_storage_mb          INT NOT NULL,
    max_campaigns_per_month INT NOT NULL,
    max_ai_generations      INT NOT NULL,       -- 0 = ИИ недоступен
    period_months           INT NOT NULL,       -- 1, 3, 6, 12
    price_rub               NUMERIC(12,2) NOT NULL,
    is_trial                BOOLEAN NOT NULL DEFAULT FALSE,
    is_active               BOOLEAN NOT NULL DEFAULT TRUE,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

COMMENT ON TABLE enterprise.tariffs IS 'Справочник тарифных планов. is_trial=TRUE → бесплатный пробный тариф (п. 4.2.1).';

-- ============================================================
-- Подписка предприятия на тариф
-- ============================================================

CREATE TABLE enterprise.subscriptions (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    tariff_id       UUID NOT NULL REFERENCES enterprise.tariffs(id),
    started_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ends_at         TIMESTAMPTZ NOT NULL,
    auto_renew      BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_subscription_dates CHECK (ends_at > started_at)
);

CREATE INDEX idx_subscriptions_enterprise ON enterprise.subscriptions(enterprise_id, ends_at DESC);

COMMENT ON TABLE enterprise.subscriptions IS 'История подписок предприятия. Активная = последняя по ends_at > NOW().';