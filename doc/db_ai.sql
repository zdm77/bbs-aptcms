/* 000001_create_schema_migrations.sql */
CREATE TABLE IF NOT EXISTS schema_migrations (
    version   TEXT PRIMARY KEY,
    applied_at TIMESTAMP NOT NULL DEFAULT NOW()
);

INSERT INTO schema_migrations (version) VALUES ('000001') ON CONFLICT DO NOTHING;


/* 000002_create_schemas.sql */
-- Создание схем и необходимых расширений
-- Idempotent: безопасно выполнять повторно

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pg_trgm";      -- Для поиска по ФИО, тексту вопросов


CREATE SCHEMA IF NOT EXISTS auth;
CREATE SCHEMA IF NOT EXISTS enterprise;
CREATE SCHEMA IF NOT EXISTS hr;
CREATE SCHEMA IF NOT EXISTS content;
CREATE SCHEMA IF NOT EXISTS campaigns;
CREATE SCHEMA IF NOT EXISTS analytics;

-- Комментарии для документации
COMMENT ON SCHEMA auth IS 'Аутентификация, роли, 2FA, аудит (п. 4.6 ТЗ)';
COMMENT ON SCHEMA enterprise IS 'Профиль предприятия, тарифы, биллинг (п. 4.2.1, 4.2.11 ТЗ)';
COMMENT ON SCHEMA hr IS 'Оргструктура, сотрудники, заметки. Содержит ПДн (п. 4.2.2, 4.2.3, 4.2.13 ТЗ)';
COMMENT ON SCHEMA content IS 'База знаний, инструкции, тесты, RAG-индексы (п. 4.2.4, 4.2.5, 4.4 ТЗ)';
COMMENT ON SCHEMA campaigns IS 'Рассылки, назначения, попытки, подтверждения (п. 4.2.6, 4.2.7 ТЗ)';
COMMENT ON SCHEMA analytics IS 'Апелляции, эскалации, уведомления, экспорт (п. 4.2.8, 4.2.9 ТЗ)';

/* 000003_auth_users_roles.sql */
-- auth: Пользователи и роли (п. 3.1, 4.6 ТЗ)
-- НЕ содержит ПДн сотрудников (это в hr.employees)

CREATE TYPE auth.user_role AS ENUM (
    'enterprise_admin',
    'hr_specialist',
    'department_head',
    'employee'
);

CREATE TYPE auth.user_status AS ENUM (
    'invited',
    'active',
    'blocked'
);

CREATE TABLE auth.users (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL,  -- FK добавится после создания enterprise.enterprises
    email           VARCHAR(255) NOT NULL,
    password_hash   VARCHAR(255) NOT NULL,
    role            auth.user_role NOT NULL,
    status          auth.user_status NOT NULL DEFAULT 'invited',
    
    -- 2FA настройки (п. 4.6)
    two_fa_enabled  BOOLEAN NOT NULL DEFAULT FALSE,
    two_fa_channel  VARCHAR(10) CHECK (two_fa_channel IN ('sms', 'email')),
    
    -- Для руководителя подразделения (п. 3.1)
    department_id   UUID,  -- FK добавится после создания hr.departments
    
    -- Метаданные
    invited_at      TIMESTAMPTZ,
    invite_expires  TIMESTAMPTZ,
    blocked_until   TIMESTAMPTZ,
    failed_attempts INT NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    CONSTRAINT uq_users_email_enterprise UNIQUE (enterprise_id, email),
    CONSTRAINT chk_invite_expiry CHECK (invite_expires > invited_at)
);

-- Индексы
CREATE INDEX idx_users_enterprise ON auth.users(enterprise_id);
CREATE INDEX idx_users_department ON auth.users(department_id) WHERE department_id IS NOT NULL;
CREATE INDEX idx_users_status ON auth.users(status);

-- Триггер автообновления updated_at
CREATE OR REPLACE FUNCTION auth.update_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_users_updated_at
    BEFORE UPDATE ON auth.users
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE auth.users IS 'Учетные записи веб-пользователей (админы, кадровики, руководители). Сотрудники аутентифицируются через campaigns.employee_sessions';
COMMENT ON COLUMN auth.users.department_id IS 'Заполняется только для роли department_head. Ограничивает видимость данных подразделением (JWT claim)';
COMMENT ON COLUMN auth.users.failed_attempts IS 'Счётчик неуспешных входов. Блокировка на 15 мин после 5 попыток (п. 4.6)';

/* 000004_auth_otp_audit.sql */
-- 000004_auth_otp_audit.sql
-- auth: OTP-коды (2FA + терминал + PWA) и журнал операций
-- Пункты ТЗ: 3.1 (роли), 4.6 (2FA, блокировки), 4.2.7 (PWA/терминал), 4.2.13 (логирование)

-- ============================================================
-- OTP-коды
-- ============================================================

CREATE TYPE auth.otp_purpose AS ENUM (
    'two_fa',           -- 6 цифр, 5 мин, для веб-входа кадровика/админа/руководителя (п. 4.6)
    'employee_login',   -- 4 цифры, 5 мин, для PWA сотрудника (п. 4.2.7)
    'terminal_access'   -- 6 цифр, 24 ч, для общего терминала подразделения (п. 4.2.7)
);

CREATE TABLE auth.otp_codes (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL,       -- FK на enterprise.enterprises добавится в 000005
    user_id         UUID,                -- auth.users.id; NULL для employee_login
    employee_id     UUID,                -- hr.employees.id; NULL для two_fa
    code_hash       VARCHAR(64) NOT NULL, -- SHA-256 хеш кода; исходный код НЕ хранится
    purpose         auth.otp_purpose NOT NULL,
    channel         VARCHAR(10),         -- 'sms' | 'email' | 'terminal'
    used            BOOLEAN NOT NULL DEFAULT FALSE,
    expires_at      TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_otp_expiry CHECK (expires_at > created_at),
    CONSTRAINT chk_otp_channel CHECK (
        (purpose = 'two_fa' AND channel IN ('sms', 'email')) OR
        (purpose = 'employee_login' AND channel = 'sms') OR
        (purpose = 'terminal_access' AND channel = 'terminal')
    )
);

-- Индексы для верификации
-- ВАЖНО: NOW() не является IMMUTABLE и не может использоваться
-- в предикате частичного индекса PostgreSQL.
-- Фильтрация по expires_at выполняется на уровне SQL-запроса.
CREATE INDEX idx_otp_user_active ON auth.otp_codes(user_id, purpose)
    WHERE used = FALSE;

CREATE INDEX idx_otp_employee_active ON auth.otp_codes(employee_id, purpose)
    WHERE used = FALSE;

CREATE INDEX idx_otp_enterprise ON auth.otp_codes(enterprise_id);

-- Индекс для фонового джоба очистки просроченных кодов
CREATE INDEX idx_otp_expired_cleanup ON auth.otp_codes(expires_at)
    WHERE used = FALSE;

COMMENT ON TABLE auth.otp_codes IS 'Одноразовые коды аутентификации. Коды хранятся только как SHA-256 хеш.';
COMMENT ON COLUMN auth.otp_codes.code_hash IS 'SHA-256 хеш OTP-кода. Исходный код никогда не сохраняется в БД.';
COMMENT ON COLUMN auth.otp_codes.purpose IS 'two_fa=6цифр/5мин, employee_login=4цифры/5мин, terminal_access=6цифр/24ч';
COMMENT ON COLUMN auth.otp_codes.channel IS 'Канал доставки: sms, email (для 2FA); sms (для PWA); terminal (для терминала)';

-- ============================================================
-- Журнал операций (аудит)
-- ============================================================

CREATE TYPE auth.audit_action_type AS ENUM (
    -- Аутентификация и безопасность (п. 4.6)
    'login_success',
    'login_failed',
    'account_blocked',
    'account_unblocked',
    'otp_sent',
    'otp_verified',
    'otp_failed',
    'two_fa_enabled',
    'two_fa_disabled',
    'two_fa_channel_changed',
    'terminal_code_issued',
    'terminal_code_used',

    -- Управление пользователями (п. 4.2.1)
    'user_invited',
    'user_role_changed',
    'user_blocked',
    'user_unblocked',

    -- Оргструктура (п. 4.2.2)
    'department_created',
    'department_updated',
    'department_deleted',
    'department_moved',
    'import_org_started',
    'import_org_completed',
    'import_org_failed',

    -- Персонал (п. 4.2.3)
    'employee_created',
    'employee_updated',
    'employee_archived',
    'employee_dismissed',
    'employee_restored',
    'import_employees_started',
    'import_employees_completed',
    'import_employees_failed',

    -- Контент и рассылки (п. 4.2.4–4.2.7)
    'instruction_published',
    'instruction_archived',
    'test_published',
    'test_archived',
    'campaign_created',
    'campaign_stopped',
    'acknowledgment_fixed',
    'acknowledgment_annulled',

    -- Аналитика и экспорт (п. 4.2.8)
    'appeal_submitted',
    'appeal_resolved',
    'escalation_sent',
    'report_exported',

    -- Прочее
    'billing_doc_status_changed',
    'bank_details_changed',
    'tariff_changed',
    'note_created',
    'note_completed'
);

CREATE TABLE auth.audit_log (
    id              BIGSERIAL PRIMARY KEY,
    enterprise_id   UUID NOT NULL,
    actor_user_id   UUID,                -- NULL для системных/автоматических действий
    actor_role      auth.user_role,
    action          auth.audit_action_type NOT NULL,
    entity_type     VARCHAR(50),         -- 'user', 'employee', 'department', 'instruction', etc.
    entity_id       UUID,
    details         JSONB,               -- Контекст: old/new value, причина, параметры импорта/экспорта
    ip_address      INET,
    user_agent      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Индексы для типовых запросов аудита (п. 4.2.13)
CREATE INDEX idx_audit_enterprise_time ON auth.audit_log(enterprise_id, created_at DESC);
CREATE INDEX idx_audit_actor ON auth.audit_log(actor_user_id, created_at DESC);
CREATE INDEX idx_audit_entity ON auth.audit_log(entity_type, entity_id, created_at DESC);
CREATE INDEX idx_audit_action ON auth.audit_log(action, created_at DESC);

COMMENT ON TABLE auth.audit_log IS 'Журнал всех значимых операций. Требование 152-ФЗ (п. 4.2.13) и п. 4.6 ТЗ.';
COMMENT ON COLUMN auth.audit_log.details IS 'JSONB-контекст действия: old_value, new_value, reason, import_stats, export_columns и т.д.';
COMMENT ON COLUMN auth.audit_log.actor_user_id IS 'NULL для системных/автоматических действий (эскалации, очистка данных, cron-задачи)';
COMMENT ON COLUMN auth.audit_log.entity_type IS 'Тип сущности: user, employee, department, instruction, test, campaign, appeal, billing_doc, bank_details, note';

/* 000005_enterprise_profile_tariffs.sql */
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

/* 000006_enterprise_billing.sql */
-- enterprise: Банковские реквизиты и реестр финансовых документов
-- Пункты ТЗ: 4.2.1 (реквизиты), 4.2.11 (биллинг, реестр документов)

-- ============================================================
-- Банковские реквизиты
-- ============================================================

CREATE TABLE enterprise.bank_details (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id       UUID NOT NULL REFERENCES enterprise.enterprises(id),
    bank_name           VARCHAR(500) NOT NULL,
    bik                 CHAR(9) NOT NULL,
    correspondent_account CHAR(20) NOT NULL,
    checking_account    CHAR(20) NOT NULL,
    recipient_name      VARCHAR(500) NOT NULL,
    recipient_inn       VARCHAR(12) NOT NULL,
    recipient_kpp       VARCHAR(9),
    is_current          BOOLEAN NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_bik_format CHECK (bik ~ '^\d{9}$'),
    CONSTRAINT chk_account_format CHECK (checking_account ~ '^\d{20}$' AND correspondent_account ~ '^\d{20}$')
);

CREATE INDEX idx_bank_details_enterprise ON enterprise.bank_details(enterprise_id);
CREATE UNIQUE INDEX idx_bank_details_current ON enterprise.bank_details(enterprise_id) WHERE is_current = TRUE;

CREATE TRIGGER trg_bank_details_updated_at
    BEFORE UPDATE ON enterprise.bank_details
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE enterprise.bank_details IS 'Банковские реквизиты предприятия. Только одна запись is_current=TRUE (п. 4.2.1).';

-- ============================================================
-- История изменений реквизитов
-- ============================================================

CREATE TABLE enterprise.bank_details_history (
    id                  BIGSERIAL PRIMARY KEY,
    bank_details_id     UUID NOT NULL REFERENCES enterprise.bank_details(id),
    changed_by          UUID NOT NULL,          -- auth.users.id
    field_name          VARCHAR(50) NOT NULL,
    old_value           TEXT,
    new_value           TEXT,
    changed_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_bank_history_details ON enterprise.bank_details_history(bank_details_id, changed_at DESC);

COMMENT ON TABLE enterprise.bank_details_history IS 'История изменений банковских реквизитов (п. 4.2.1, 4.2.13).';

-- ============================================================
-- Реестр финансовых документов
-- ============================================================

CREATE TYPE enterprise.doc_type AS ENUM (
    'invoice',          -- Счёт
    'upd',              -- УПД
    'contract',         -- Договор
    'supplement',       -- Доп. соглашение
    'act'               -- Акт
);

CREATE TYPE enterprise.payment_status AS ENUM (
    'unpaid',
    'partially_paid',
    'paid'
);

CREATE TABLE enterprise.billing_documents (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    doc_type        enterprise.doc_type NOT NULL,
    doc_number      VARCHAR(50) NOT NULL,
    issued_at       DATE NOT NULL,
    amount_rub      NUMERIC(12,2) NOT NULL,
    payment_status  enterprise.payment_status NOT NULL DEFAULT 'unpaid',
    paid_at         DATE,
    file_url        TEXT,                       -- Путь к PDF в хранилище
    comment         TEXT,
    parent_doc_id   UUID REFERENCES enterprise.billing_documents(id), -- связь счёт↔УПД↔акт
    is_auto_generated BOOLEAN NOT NULL DEFAULT FALSE,
    created_by      UUID,                       -- auth.users.id (NULL для автогенерации)
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_amount_positive CHECK (amount_rub >= 0),
    CONSTRAINT chk_paid_date CHECK (paid_at >= issued_at)
);

CREATE INDEX idx_billing_docs_enterprise ON enterprise.billing_documents(enterprise_id, issued_at DESC);
CREATE INDEX idx_billing_docs_parent ON enterprise.billing_documents(parent_doc_id) WHERE parent_doc_id IS NOT NULL;

CREATE TRIGGER trg_billing_docs_updated_at
    BEFORE UPDATE ON enterprise.billing_documents
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE enterprise.billing_documents IS 'Реестр финансовых документов (п. 4.2.11). Автогенерированные документы не удаляются.';
COMMENT ON COLUMN enterprise.billing_documents.parent_doc_id IS 'Связь: счёт→УПД→акт, договор→доп.соглашение (п. 4.2.11).';

/* 000007_hr_departments.sql */
-- hr: Организационная структура (подразделения)
-- Пункты ТЗ: 4.2.2 (дерево, импорт, удаление/перемещение, документы подразделения)
-- ВНИМАНИЕ: Данная версия НЕ использует расширение ltree.
-- Материализованный путь хранится как TEXT в формате '/root_id/child_id/grandchild_id/'

-- ============================================================
-- Типы подразделений
-- ============================================================

CREATE TYPE hr.department_type AS ENUM (
    'workshop',     -- Цех
    'section',      -- Участок
    'brigade',      -- Бригада
    'department',   -- Отдел
    'sector'        -- Сектор
);

-- ============================================================
-- Подразделения
-- ============================================================

CREATE TABLE hr.departments (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    parent_id       UUID REFERENCES hr.departments(id),
    name            VARCHAR(300) NOT NULL,
    code            VARCHAR(50),                  -- Код подразделения для импорта/интеграций
    dept_type       hr.department_type NOT NULL,
    depth           SMALLINT NOT NULL DEFAULT 1,  -- 1 = верхний уровень, макс. 5
    materialized_path TEXT NOT NULL DEFAULT '/',   -- '/id1/id2/id3/' — путь от корня до себя включительно
    head_user_id    UUID,                         -- auth.users.id руководителя; назначение ТОЛЬКО через «Пользователи и роли»
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_department_name_parent UNIQUE (enterprise_id, parent_id, name),
    CONSTRAINT chk_department_depth CHECK (depth BETWEEN 1 AND 5)
);

-- Индексы
CREATE INDEX idx_departments_enterprise ON hr.departments(enterprise_id);
CREATE INDEX idx_departments_parent ON hr.departments(parent_id);
-- GIN-индекс по триграммам для быстрого поиска поддерева через LIKE '/id/%'
CREATE INDEX idx_departments_path_trgm ON hr.departments USING GIN(materialized_path gin_trgm_ops);
-- Обычный B-tree индекс для точных совпадений и сортировки
CREATE INDEX idx_departments_path_btree ON hr.departments(materialized_path);
CREATE INDEX idx_departments_head ON hr.departments(head_user_id) WHERE head_user_id IS NOT NULL;
CREATE INDEX idx_departments_code ON hr.departments(enterprise_id, code) WHERE code IS NOT NULL;

-- Триггер автообновления updated_at
CREATE TRIGGER trg_departments_updated_at
    BEFORE UPDATE ON hr.departments
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE hr.departments IS 'Иерархическое дерево подразделений предприятия. Макс. глубина 5 уровней (п. 4.2.2). Без расширения ltree.';
COMMENT ON COLUMN hr.departments.code IS 'Код подразделения для массового импорта и интеграций. Рекомендуется заполнять при выгрузке из внешних систем.';
COMMENT ON COLUMN hr.departments.depth IS 'Вычисляемая глубина в дереве. 1 = корневой элемент, макс. 5.';
COMMENT ON COLUMN hr.departments.materialized_path IS 'Материализованный путь в формате /id1/id2/id3/. Используется для запросов поддерева (WHERE materialized_path LIKE ''/root_id/%'') и проверки предков.';
COMMENT ON COLUMN hr.departments.head_user_id IS 'Руководитель подразделения. Назначается ТОЛЬКО через auth.users (роль department_head). Не редактируется из карточки подразделения.';

-- ============================================================
-- Функции для работы с материализованным путём
-- ============================================================

-- Вычисление materialized_path и depth при INSERT/UPDATE
CREATE OR REPLACE FUNCTION hr.compute_department_path()
RETURNS TRIGGER AS $$
DECLARE
    v_parent_path TEXT;
    v_parent_depth SMALLINT;
BEGIN
    IF NEW.parent_id IS NULL THEN
        NEW.materialized_path := '/' || NEW.id::TEXT || '/';
        NEW.depth := 1;
    ELSE
        SELECT materialized_path, depth INTO v_parent_path, v_parent_depth
        FROM hr.departments WHERE id = NEW.parent_id;

        IF NOT FOUND THEN
            RAISE EXCEPTION 'Parent department % not found', NEW.parent_id;
        END IF;

        NEW.materialized_path := v_parent_path || NEW.id::TEXT || '/';
        NEW.depth := v_parent_depth + 1;
    END IF;

    IF NEW.depth > 5 THEN
        RAISE EXCEPTION 'Department hierarchy depth exceeds maximum of 5 levels (got %)', NEW.depth;
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_compute_department_path
    BEFORE INSERT OR UPDATE OF parent_id ON hr.departments
    FOR EACH ROW EXECUTE FUNCTION hr.compute_department_path();

-- Обновление путей всех потомков при перемещении подразделения
CREATE OR REPLACE FUNCTION hr.update_children_paths()
RETURNS TRIGGER AS $$
BEGIN
    -- Срабатывает только если materialized_path изменился (т.е. произошло перемещение)
    IF OLD.materialized_path IS DISTINCT FROM NEW.materialized_path THEN
        UPDATE hr.departments
        SET materialized_path = NEW.materialized_path || SUBSTRING(materialized_path FROM LENGTH(OLD.materialized_path) + 1),
            depth = NEW.depth + (depth - OLD.depth)
        WHERE materialized_path LIKE OLD.materialized_path || '%'
          AND id != NEW.id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_update_children_paths
    AFTER UPDATE OF materialized_path ON hr.departments
    FOR EACH ROW EXECUTE FUNCTION hr.update_children_paths();

COMMENT ON FUNCTION hr.compute_department_path() IS 'Автоматически вычисляет materialized_path и depth при создании или перемещении подразделения. Проверяет лимит глубины 5.';
COMMENT ON FUNCTION hr.update_children_paths() IS 'Каскадно обновляет materialized_path и depth всех потомков при перемещении родительского подразделения.';

-- ============================================================
-- Документы подразделения
-- ============================================================

CREATE TABLE hr.department_documents (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    department_id   UUID NOT NULL REFERENCES hr.departments(id) ON DELETE CASCADE,
    file_url        TEXT NOT NULL,
    file_name       VARCHAR(500) NOT NULL,
    file_size_bytes BIGINT NOT NULL,
    mime_type       VARCHAR(100) NOT NULL,
    description     TEXT,
    uploaded_by     UUID NOT NULL,                -- auth.users.id
    uploaded_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_dept_docs_department ON hr.department_documents(department_id);

COMMENT ON TABLE hr.department_documents IS 'Документы, прикреплённые к подразделению: распорядок, схемы эвакуации и пр. (п. 4.2.2).';

-- ============================================================
-- Журнал операций над оргструктурой
-- ============================================================

CREATE TABLE hr.department_operations_log (
    id              BIGSERIAL PRIMARY KEY,
    enterprise_id   UUID NOT NULL,
    department_id   UUID NOT NULL,
    operation       VARCHAR(20) NOT NULL,          -- 'created', 'updated', 'moved', 'deleted'
    actor_user_id   UUID NOT NULL,
    source_parent_id UUID,
    target_parent_id UUID,
    details         JSONB,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_dept_ops_enterprise ON hr.department_operations_log(enterprise_id, created_at DESC);
CREATE INDEX idx_dept_ops_department ON hr.department_operations_log(department_id, created_at DESC);

COMMENT ON TABLE hr.department_operations_log IS 'Журнал операций над оргструктурой. Дублирует записи в auth.audit_log для быстрого доступа из UI оргструктуры.';

/* 000008_hr_employees_positions.sql */
-- hr: Справочник должностей и карточки сотрудников (⚠️ содержит ПДн)
-- Пункты ТЗ: 4.2.3 (карточка, статусы, архивация/увольнение, импорт)

-- ============================================================
-- Справочник должностей
-- ============================================================

CREATE TABLE hr.positions (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    name            VARCHAR(300) NOT NULL,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_position_name UNIQUE (enterprise_id, name)
);

CREATE INDEX idx_positions_enterprise ON hr.positions(enterprise_id);

COMMENT ON TABLE hr.positions IS 'Справочник должностей предприятия. Используется для адресации рассылок по должностям (п. 4.2.6).';

-- ============================================================
-- Статусы сотрудника
-- ============================================================

CREATE TYPE hr.employee_status AS ENUM (
    'active',       -- Получает материалы и тесты
    'archived',     -- Доступ приостановлен, история сохранена, обратимо
    'dismissed'     -- Доступ закрыт, история сохранена, необратимо
);

-- ============================================================
-- Карточки сотрудников (⚠️ ПДн — 152-ФЗ)
-- ============================================================

CREATE TABLE hr.employees (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id       UUID NOT NULL REFERENCES enterprise.enterprises(id),
    department_id       UUID NOT NULL REFERENCES hr.departments(id),
    position_id         UUID NOT NULL REFERENCES hr.positions(id),

    -- Персональные данные
    full_name           VARCHAR(500) NOT NULL,
    tab_number          VARCHAR(50) NOT NULL,       -- Табельный номер: уникален в пределах предприятия
    phone               VARCHAR(20) NOT NULL,
    email               VARCHAR(255),
    photo_url           TEXT,
    hire_date           DATE NOT NULL,

    -- Документы
    job_instruction_url TEXT,                       -- Должностная инструкция (PDF)
    employment_contract_url TEXT,                   -- Трудовой договор (скан)

    -- Статус и жизненный цикл
    status              hr.employee_status NOT NULL DEFAULT 'active',
    archived_at         TIMESTAMPTZ,
    dismissed_at        TIMESTAMPTZ,
    status_reason       TEXT,                       -- Причина архивации/увольнения (опционально)
    restored_from_archive_at TIMESTAMPTZ,           -- Дата восстановления из архива

    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Уникальность табельного номера и телефона в пределах предприятия
    CONSTRAINT uq_employee_tab_number UNIQUE (enterprise_id, tab_number),
    CONSTRAINT uq_employee_phone UNIQUE (enterprise_id, phone),

    -- Архивация/увольнение: даты должны быть согласованы со статусом
    CONSTRAINT chk_employee_status_dates CHECK (
        (status = 'active' AND archived_at IS NULL AND dismissed_at IS NULL) OR
        (status = 'archived' AND archived_at IS NOT NULL AND dismissed_at IS NULL) OR
        (status = 'dismissed' AND dismissed_at IS NOT NULL)
    )
);

-- Индексы
CREATE INDEX idx_employees_enterprise ON hr.employees(enterprise_id);
CREATE INDEX idx_employees_department ON hr.employees(department_id);
CREATE INDEX idx_employees_position ON hr.employees(position_id);
CREATE INDEX idx_employees_status ON hr.employees(status);
CREATE INDEX idx_employees_full_name_trgm ON hr.employees USING GIN(full_name gin_trgm_ops);  -- Поиск по ФИО
CREATE INDEX idx_employees_hire_date ON hr.employees(hire_date);

-- Триггер auto-update
CREATE TRIGGER trg_employees_updated_at
    BEFORE UPDATE ON hr.employees
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE hr.employees IS 'Карточки сотрудников. Содержит ПДн (152-ФЗ). Табельный номер используется для входа с терминала (п. 4.2.7).';
COMMENT ON COLUMN hr.employees.tab_number IS 'Табельный номер. Уникален в пределах предприятия. Используется для аутентификации на общем терминале.';
COMMENT ON COLUMN hr.employees.status IS 'active=получает материалы, archived=доступ приостановлен (обратимо), dismissed=доступ закрыт (необратимо).';
COMMENT ON COLUMN hr.employees.status_reason IS 'Причина архивации/увольнения. Опциональное поле, заполняется при смене статуса (п. 4.2.3).';

-- ============================================================
-- История изменений статуса сотрудника
-- ============================================================

CREATE TABLE hr.employee_status_history (
    id              BIGSERIAL PRIMARY KEY,
    employee_id     UUID NOT NULL REFERENCES hr.employees(id),
    old_status      hr.employee_status NOT NULL,
    new_status      hr.employee_status NOT NULL,
    reason          TEXT,
    actor_user_id   UUID NOT NULL,                -- Кто выполнил действие
    changed_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_emp_status_history_employee ON hr.employee_status_history(employee_id, changed_at DESC);

COMMENT ON TABLE hr.employee_status_history IS 'История изменений статуса сотрудника: архивация, увольнение, восстановление (п. 4.2.3).';

/* 000009_hr_notes.sql */
-- hr: Заметки и напоминания кадровика
-- Пункты ТЗ: 4.2.3 (заметки, напоминания, привязка к сотруднику/подразделению)

CREATE TYPE hr.note_status AS ENUM (
    'active',       -- Активна
    'completed',    -- Выполнена
    'overdue'       -- Просрочена (автопереход при наступлении remind_at)
);

CREATE TABLE hr.notes (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    author_user_id  UUID NOT NULL,                -- auth.users.id автора; только автор может редактировать/удалять
    text            TEXT NOT NULL,                -- До 2000 символов (проверка на уровне приложения)
    employee_id     UUID REFERENCES hr.employees(id),  -- Опциональная привязка к сотруднику
    department_id   UUID REFERENCES hr.departments(id), -- Опциональная привязка к подразделению
    remind_at       TIMESTAMPTZ,                  -- Дата/время напоминания; NULL = без напоминания
    status          hr.note_status NOT NULL DEFAULT 'active',
    completed_by    UUID,                         -- auth.users.id того, кто отметил выполненной
    completed_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_note_text_length CHECK (char_length(text) <= 2000),
    CONSTRAINT chk_note_completed CHECK (
        (status != 'completed' AND completed_by IS NULL AND completed_at IS NULL) OR
        (status = 'completed' AND completed_at IS NOT NULL)
    )
);

-- Индексы
CREATE INDEX idx_notes_enterprise ON hr.notes(enterprise_id);
CREATE INDEX idx_notes_author ON hr.notes(author_user_id);
CREATE INDEX idx_notes_employee ON hr.notes(employee_id) WHERE employee_id IS NOT NULL;
CREATE INDEX idx_notes_department ON hr.notes(department_id) WHERE department_id IS NOT NULL;
CREATE INDEX idx_notes_remind_at ON hr.notes(remind_at) WHERE status = 'active' AND remind_at IS NOT NULL;
CREATE INDEX idx_notes_status ON hr.notes(status);

-- Триггер auto-update
CREATE TRIGGER trg_notes_updated_at
    BEFORE UPDATE ON hr.notes
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE hr.notes IS 'Персональные заметки кадровика с опцией напоминания. Не видны сотрудникам и руководителям подразделений (п. 4.2.3).';
COMMENT ON COLUMN hr.notes.author_user_id IS 'Автор заметки. Только автор может редактировать/удалять. Другие кадровики могут отметить выполненной.';
COMMENT ON COLUMN hr.notes.remind_at IS 'Дата/время напоминания. При наступлении → push/email уведомление + автопереход в overdue.';
COMMENT ON COLUMN hr.notes.status IS 'active → completed (вручную) или overdue (автоматически при remind_at < NOW()).';

-- ============================================================
-- Отложенные FK из предыдущих миграций
-- ============================================================

-- auth.otp_codes.enterprise_id → enterprise.enterprises (из 000004)
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.table_constraints
        WHERE constraint_name = 'fk_otp_enterprise'
    ) THEN
        ALTER TABLE auth.otp_codes
            ADD CONSTRAINT fk_otp_enterprise
            FOREIGN KEY (enterprise_id) REFERENCES enterprise.enterprises(id);
    END IF;
END $$;

-- auth.users.enterprise_id → enterprise.enterprises (из 000002)
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.table_constraints
        WHERE constraint_name = 'fk_users_enterprise'
    ) THEN
        ALTER TABLE auth.users
            ADD CONSTRAINT fk_users_enterprise
            FOREIGN KEY (enterprise_id) REFERENCES enterprise.enterprises(id);
    END IF;
END $$;

-- auth.users.department_id → hr.departments (из 000002)
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.table_constraints
        WHERE constraint_name = 'fk_users_department'
    ) THEN
        ALTER TABLE auth.users
            ADD CONSTRAINT fk_users_department
            FOREIGN KEY (department_id) REFERENCES hr.departments(id);
    END IF;
END $$;

-- hr.departments.head_user_id → auth.users (из 000007)
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.table_constraints
        WHERE constraint_name = 'fk_department_head'
    ) THEN
        ALTER TABLE hr.departments
            ADD CONSTRAINT fk_department_head
            FOREIGN KEY (head_user_id) REFERENCES auth.users(id);
    END IF;
END $$;

COMMENT ON CONSTRAINT fk_otp_enterprise ON auth.otp_codes IS 'FK добавлена в 000009 (отложена из 000004)';
COMMENT ON CONSTRAINT fk_users_enterprise ON auth.users IS 'FK добавлена в 000009 (отложена из 000002)';
COMMENT ON CONSTRAINT fk_users_department ON auth.users IS 'FK добавлена в 000009 (отложена из 000002)';
COMMENT ON CONSTRAINT fk_department_head ON hr.departments IS 'FK добавлена в 000009 (отложена из 000007)';

/* 000010_content_knowledge_base.sql */
-- content: База знаний предприятия (источники для ИИ-генерации)
-- Пункты ТЗ: 4.2.4 (загрузка, категории, OCR, индексация, статусы), 4.4 (RAG), 4.2.10 (форматы файлов)
-- ВНИМАНИЕ: Данная версия НЕ использует pgvector. Векторные эмбеддинги хранятся как TEXT/JSONB
-- и обрабатываются внешним сервисом или приложением. Индексация выполняется на уровне приложения.

-- ============================================================
-- Категории документов базы знаний
-- ============================================================

CREATE TYPE content.kb_category AS ENUM (
    'equipment',          -- Оборудование
    'machinery',          -- Машины и спецтехника
    'safety',             -- Техника безопасности
    'fire_safety',        -- Пожарная безопасность
    'regulatory'          -- Нормативный документ (ГОСТ, СНиП и т.д.)
);

-- ============================================================
-- Статусы обработки документа
-- ============================================================

CREATE TYPE content.kb_doc_status AS ENUM (
    'uploaded',           -- Загружен, ожидает обработки
    'processing',         -- Распознавание / извлечение текста
    'indexed',            -- Проиндексирован, доступен как источник генерации
    'error'               -- Ошибка обработки
);

-- ============================================================
-- Документы базы знаний
-- ============================================================

CREATE TABLE content.kb_documents (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    title           VARCHAR(500) NOT NULL,
    category        content.kb_category NOT NULL,
    file_url        TEXT NOT NULL,                -- Путь в файловом хранилище
    file_name       VARCHAR(500) NOT NULL,
    file_size_bytes BIGINT NOT NULL,
    mime_type       VARCHAR(100) NOT NULL,
    status          content.kb_doc_status NOT NULL DEFAULT 'uploaded',
    error_message   TEXT,                         -- Описание ошибки при status='error'

    -- Опциональная привязка к оргструктуре или оборудованию
    department_id   UUID REFERENCES hr.departments(id),
    equipment_name  VARCHAR(300),                 -- Название оборудования/машины (свободный текст)

    -- Метаданные обработки
    text_extracted  BOOLEAN NOT NULL DEFAULT FALSE, -- Удалось ли извлечь текст
    ocr_applied     BOOLEAN NOT NULL DEFAULT FALSE, -- Применялся ли OCR
    chunks_count    INT NOT NULL DEFAULT 0,          -- Число чанков после индексации
    indexed_at      TIMESTAMPTZ,                     -- Когда документ стал indexed
    processed_at    TIMESTAMPTZ,                     -- Последняя попытка обработки

    uploaded_by     UUID NOT NULL,                -- auth.users.id
    uploaded_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_kb_file_size CHECK (file_size_bytes > 0 AND file_size_bytes <= 52428800) -- 50 MB max (п. 4.2.10)
);

CREATE INDEX idx_kb_docs_enterprise ON content.kb_documents(enterprise_id);
CREATE INDEX idx_kb_docs_category ON content.kb_documents(category);
CREATE INDEX idx_kb_docs_status ON content.kb_documents(status);
CREATE INDEX idx_kb_docs_department ON content.kb_documents(department_id) WHERE department_id IS NOT NULL;

CREATE TRIGGER trg_kb_docs_updated_at
    BEFORE UPDATE ON content.kb_documents
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE content.kb_documents IS 'Документы базы знаний предприятия. Источники для ИИ-генерации инструкций и тестов (п. 4.2.4).';
COMMENT ON COLUMN content.kb_documents.status IS 'uploaded → processing → indexed (доступен как источник) или error. Только indexed может быть выбран при генерации.';
COMMENT ON COLUMN content.kb_documents.text_extracted IS 'TRUE если текст успешно извлечён. FALSE = файл сохранён, но не может быть источником генерации.';
COMMENT ON COLUMN content.kb_documents.equipment_name IS 'Название оборудования/машины для привязки. Свободный текст, не справочник.';
COMMENT ON COLUMN content.kb_documents.chunks_count IS 'Число текстовых чанков после RAG-индексации. 0 = ещё не проиндексирован.';

-- ============================================================
-- Чанки текста для RAG (без pgvector)
-- ============================================================

CREATE TABLE content.kb_chunks (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    document_id     UUID NOT NULL REFERENCES content.kb_documents(id) ON DELETE CASCADE,
    chunk_index     INT NOT NULL,                 -- Порядковый номер чанка в документе
    text            TEXT NOT NULL,                -- Текст чанка
    source_page     INT,                          -- Номер страницы/раздела в исходном документе
    embedding_text  TEXT,                         -- Текстовое представление эмбеддинга (для внешней обработки)
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_kb_chunk_index UNIQUE (document_id, chunk_index)
);

CREATE INDEX idx_kb_chunks_document ON content.kb_chunks(document_id);

COMMENT ON TABLE content.kb_chunks IS 'Текстовые чанки документов базы знаний для RAG-поиска. Эмбеддинги хранятся как TEXT и обрабатываются вне БД.';
COMMENT ON COLUMN content.kb_chunks.embedding_text IS 'Текстовое представление вектора эмбеддинга. Формат зависит от внешнего сервиса индексации.';
COMMENT ON COLUMN content.kb_chunks.source_page IS 'Номер страницы или раздела в исходном документе для прослеживаемости ссылок в сгенерированном контенте.';

/* 000011_content_instructions.sql */
-- content: Инструкции (ИИ-конструктор), версии, шаблоны
-- Пункты ТЗ: 4.2.4 (типы, режимы, разделы, версионность, жизненный цикл, шаблоны, лимиты)

-- ============================================================
-- Типы и режимы инструкций
-- ============================================================

CREATE TYPE content.instruction_type AS ENUM (
    'introductory',       -- Вводная по предприятию
    'worksite',           -- По производственному участку
    'equipment',          -- По оборудованию / станку / машине
    'safety',             -- По технике безопасности
    'fire_safety'         -- По пожарной безопасности
);

CREATE TYPE content.instruction_mode AS ENUM (
    'brief',              -- Краткая (1–3 страницы, тезисы)
    'full'                -- Полная (подробный документ с разделами)
);

CREATE TYPE content.instruction_status AS ENUM (
    'draft',              -- Черновик
    'review',             -- На проверке
    'published',          -- Опубликована (доступна для рассылки и генерации тестов)
    'archived'            -- В архиве (скрыта из выбора, история сохранена)
);

-- ============================================================
-- Шаблоны инструкций
-- ============================================================

CREATE TABLE content.instruction_templates (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    name            VARCHAR(300) NOT NULL,
    instruction_type content.instruction_type NOT NULL,
    mode            content.instruction_mode NOT NULL,
    sections        JSONB NOT NULL DEFAULT '[]',  -- Массив выбранных разделов
    source_doc_ids  UUID[] NOT NULL DEFAULT '{}', -- Массив ID документов-источников
    created_by      UUID NOT NULL,                -- auth.users.id
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_instr_templates_enterprise ON content.instruction_templates(enterprise_id);

CREATE TRIGGER trg_instr_templates_updated_at
    BEFORE UPDATE ON content.instruction_templates
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE content.instruction_templates IS 'Шаблоны параметров генерации инструкций. Не содержат текст, только pre-fill формы (п. 4.2.4).';
COMMENT ON COLUMN content.instruction_templates.sections IS 'JSONB-массив выбранных разделов: ["purpose", "safety_requirements", "work_procedure", "emergency_actions", "source_diagrams"]';
COMMENT ON COLUMN content.instruction_templates.source_doc_ids IS 'Массив UUID документов базы знаний, выбранных как источники генерации.';

-- ============================================================
-- Инструкции
-- ============================================================

CREATE TABLE content.instructions (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    template_id     UUID REFERENCES content.instruction_templates(id),
    title           VARCHAR(500) NOT NULL,
    instruction_type content.instruction_type NOT NULL,
    mode            content.instruction_mode NOT NULL,
    language        VARCHAR(10) NOT NULL DEFAULT 'ru', -- Язык контента (не переводится при смене UI-языка)
    department_id   UUID REFERENCES hr.departments(id), -- Привязка к подразделению/участку
    equipment_name  VARCHAR(300),                       -- Название оборудования (если type=equipment)
    sections        JSONB NOT NULL DEFAULT '[]',
    status          content.instruction_status NOT NULL DEFAULT 'draft',
    current_version INT NOT NULL DEFAULT 0,             -- 0 = черновик без опубликованных версий
    ai_generations_used INT NOT NULL DEFAULT 0,         -- Счётчик генераций для этого документа
    created_by      UUID NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_instructions_enterprise ON content.instructions(enterprise_id);
CREATE INDEX idx_instructions_status ON content.instructions(status);
CREATE INDEX idx_instructions_department ON content.instructions(department_id) WHERE department_id IS NOT NULL;
CREATE INDEX idx_instructions_type ON content.instructions(instruction_type);

CREATE TRIGGER trg_instructions_updated_at
    BEFORE UPDATE ON content.instructions
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE content.instructions IS 'Инструкции, сгенерированные через ИИ-конструктор. Каждая публикация создаёт новую версию (п. 4.2.4).';
COMMENT ON COLUMN content.instructions.current_version IS 'Номер последней опубликованной версии. 0 = нет опубликованных версий (черновик).';
COMMENT ON COLUMN content.instructions.language IS 'Язык контента инструкции. Не меняется автоматически при смене языка интерфейса предприятия.';

-- ============================================================
-- Версии инструкций
-- ============================================================

CREATE TABLE content.instruction_versions (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    instruction_id  UUID NOT NULL REFERENCES content.instructions(id),
    version         INT NOT NULL,                   -- v1, v2, v3...
    content_html    TEXT NOT NULL,                  -- HTML-контент инструкции
    content_pdf_url TEXT,                           -- Ссылка на PDF-версию
    source_refs     JSONB NOT NULL DEFAULT '[]',    -- Ссылки на источники: [{doc_id, chunk_id, page, text_snippet}]
    published_by    UUID NOT NULL,                  -- auth.users.id
    published_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_instruction_version UNIQUE (instruction_id, version)
);

CREATE INDEX idx_instr_versions_instruction ON content.instruction_versions(instruction_id, version DESC);

COMMENT ON TABLE content.instruction_versions IS 'Версии инструкций. Каждая публикация = новая запись. Ранее разосланные версии сохраняются (п. 4.2.4).';
COMMENT ON COLUMN content.instruction_versions.source_refs IS 'JSONB-массив ссылок на фрагменты источников для прослеживаемости: [{kb_document_id, kb_chunk_id, source_page, text_snippet}]';

-- ============================================================
-- Лог использования ИИ-генераций (для контроля лимитов тарифа)
-- ============================================================

CREATE TABLE content.ai_generation_log (
    id              BIGSERIAL PRIMARY KEY,
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    user_id         UUID NOT NULL,                  -- auth.users.id
    generation_type VARCHAR(20) NOT NULL,            -- 'instruction' | 'test'
    entity_id       UUID,                           -- instruction_id или test_id
    template_id     UUID,                           -- Если использовался шаблон
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_ai_gen_log_enterprise_month ON content.ai_generation_log(enterprise_id, created_at);

COMMENT ON TABLE content.ai_generation_log IS 'Лог всех ИИ-генераций для контроля лимитов тарифа (п. 4.2.1, 4.2.4, 4.2.5).';
COMMENT ON COLUMN content.ai_generation_log.generation_type IS 'instruction = генерация инструкции, test = генерация теста.';

/* 000012_content_tests_questions.sql */
-- content: Тесты (ИИ-конструктор), вопросы, шаблоны тестов
-- Пункты ТЗ: 4.2.5 (генерация, типы вопросов, порог, попытки, confidence, апелляции, версионность)

-- ============================================================
-- Типы вопросов
-- ============================================================

CREATE TYPE content.question_type AS ENUM (
    'single_choice',      -- Одиночный выбор
    'multiple_choice',    -- Множественный выбор
    'open_answer'         -- Открытый ответ
);

-- ============================================================
-- Статусы тестов
-- ============================================================

CREATE TYPE content.test_status AS ENUM (
    'draft',              -- Черновик
    'review',             -- На проверке
    'active',             -- Активен (доступен для рассылки)
    'archived'            -- В архиве
);

-- ============================================================
-- Шаблоны тестов
-- ============================================================

CREATE TABLE content.test_templates (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id       UUID NOT NULL REFERENCES enterprise.enterprises(id),
    name                VARCHAR(300) NOT NULL,
    question_types      JSONB NOT NULL DEFAULT '[]',  -- Массив типов вопросов
    questions_count     INT,                          -- Целевое число вопросов
    pass_threshold_pct  SMALLINT,                     -- Порог прохождения (%)
    max_attempts        INT,                          -- NULL = без ограничений
    confidence_threshold NUMERIC(3,2),                -- 0.50–0.95, NULL = дефолт 0.75
    allow_appeal        BOOLEAN,                      -- Разрешена ли апелляция
    timer_minutes       INT,                          -- Таймер (NULL = без таймера)
    shuffle_questions   BOOLEAN NOT NULL DEFAULT FALSE,
    shuffle_options     BOOLEAN NOT NULL DEFAULT FALSE,
    show_result_immediately BOOLEAN NOT NULL DEFAULT TRUE,
    show_explanation    BOOLEAN NOT NULL DEFAULT FALSE,
    created_by          UUID NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_test_tpl_threshold CHECK (pass_threshold_pct BETWEEN 1 AND 100),
    CONSTRAINT chk_test_tpl_confidence CHECK (confidence_threshold IS NULL OR confidence_threshold BETWEEN 0.50 AND 0.95)
);

CREATE INDEX idx_test_templates_enterprise ON content.test_templates(enterprise_id);

CREATE TRIGGER trg_test_templates_updated_at
    BEFORE UPDATE ON content.test_templates
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE content.test_templates IS 'Шаблоны параметров генерации тестов. Не содержат вопросы, только pre-fill формы (п. 4.2.5).';

-- ============================================================
-- Тесты
-- ============================================================

CREATE TABLE content.tests (
    id                      UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id           UUID NOT NULL REFERENCES enterprise.enterprises(id),
    template_id             UUID REFERENCES content.test_templates(id),
    title                   VARCHAR(500) NOT NULL,
    instruction_version_id  UUID REFERENCES content.instruction_versions(id), -- Привязка к конкретной версии инструкции
    kb_document_id          UUID REFERENCES content.kb_documents(id),         -- Или к документу базы знаний
    status                  content.test_status NOT NULL DEFAULT 'draft',
    pass_threshold_pct      SMALLINT NOT NULL DEFAULT 70,
    max_attempts            INT,                          -- NULL = без ограничений
    confidence_threshold    NUMERIC(3,2) NOT NULL DEFAULT 0.75,
    allow_appeal            BOOLEAN NOT NULL DEFAULT TRUE,
    timer_minutes           INT,
    shuffle_questions       BOOLEAN NOT NULL DEFAULT FALSE,
    shuffle_options         BOOLEAN NOT NULL DEFAULT FALSE,
    show_result_immediately BOOLEAN NOT NULL DEFAULT TRUE,
    show_explanation        BOOLEAN NOT NULL DEFAULT FALSE,
    reviewed_by_humans      BOOLEAN NOT NULL DEFAULT FALSE, -- Был ли тест просмотрен кадровиком целиком
    created_by              UUID NOT NULL,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_test_threshold CHECK (pass_threshold_pct BETWEEN 1 AND 100),
    CONSTRAINT chk_test_confidence CHECK (confidence_threshold BETWEEN 0.50 AND 0.95),
    CONSTRAINT chk_test_source CHECK (
        (instruction_version_id IS NOT NULL AND kb_document_id IS NULL) OR
        (instruction_version_id IS NULL AND kb_document_id IS NOT NULL) OR
        (instruction_version_id IS NOT NULL AND kb_document_id IS NOT NULL) -- несколько источников
    )
);

CREATE INDEX idx_tests_enterprise ON content.tests(enterprise_id);
CREATE INDEX idx_tests_status ON content.tests(status);
CREATE INDEX idx_tests_instruction_version ON content.tests(instruction_version_id) WHERE instruction_version_id IS NOT NULL;

CREATE TRIGGER trg_tests_updated_at
    BEFORE UPDATE ON content.tests
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE content.tests IS 'Тесты, сгенерированные через ИИ-конструктор. Привязаны к версии инструкции или документу БЗ (п. 4.2.5).';
COMMENT ON COLUMN content.tests.confidence_threshold IS 'Порог уверенности ИИ для автопроверки открытых ответов. Ниже порога → «Требует проверки кадровиком» (п. 4.2.5).';
COMMENT ON COLUMN content.tests.reviewed_by_humans IS 'TRUE = кадровик просмотрел весь тест перед публикацией. FALSE = публикация с предупреждением «Вопросы сформированы ИИ».';

-- ============================================================
-- Вопросы теста
-- ============================================================

CREATE TABLE content.test_questions (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    test_id         UUID NOT NULL REFERENCES content.tests(id) ON DELETE CASCADE,
    sort_order      INT NOT NULL,                   -- Порядок отображения (может меняться при shuffle)
    question_type   content.question_type NOT NULL,
    text            TEXT NOT NULL,                  -- Текст вопроса
    points          SMALLINT NOT NULL DEFAULT 1,    -- Баллы за вопрос
    source_ref      JSONB,                          -- {kb_document_id, kb_chunk_id, source_page, text_snippet}
    options         JSONB,                          -- Для single/multiple_choice: [{id, text, is_correct}]
    reference_answer TEXT,                          -- Для open_answer: эталонный ответ для семантического сравнения
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_question_points CHECK (points > 0),
    CONSTRAINT chk_question_options CHECK (
        (question_type IN ('single_choice', 'multiple_choice') AND options IS NOT NULL AND reference_answer IS NULL) OR
        (question_type = 'open_answer' AND options IS NULL AND reference_answer IS NOT NULL)
    )
);

CREATE INDEX idx_test_questions_test ON content.test_questions(test_id, sort_order);

CREATE TRIGGER trg_test_questions_updated_at
    BEFORE UPDATE ON content.test_questions
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE content.test_questions IS 'Вопросы теста. Каждый вопрос сохраняет ссылку на фрагмент источника (п. 4.2.5).';
COMMENT ON COLUMN content.test_questions.options IS 'JSONB-массив вариантов ответа для закрытых вопросов: [{"id":"opt1","text":"...","is_correct":true}, ...]';
COMMENT ON COLUMN content.test_questions.reference_answer IS 'Эталонный ответ для открытого вопроса. Используется для семантического сравнения с confidence score.';
COMMENT ON COLUMN content.test_questions.source_ref IS 'Ссылка на фрагмент источника: {kb_document_id, kb_chunk_id, source_page, text_snippet}. Для прослеживаемости.';

/* 000013_campaigns_core.sql */
-- campaigns: Кампании рассылок и назначения материалов сотрудникам
-- Пункты ТЗ: 4.2.6 (адресация, параметры, периодичность, каналы, лимиты), 4.2.1 (лимит рассылок в тарифе)

-- ============================================================
-- Типы контента рассылки
-- ============================================================

CREATE TYPE campaigns.content_type AS ENUM (
    'instruction',      -- Инструкция (cloud-view + PDF)
    'test',             -- Тест (ссылка на прохождение)
    'info_alert',       -- Информационное оповещение (текст + вложения)
    'custom_message'    -- Произвольное сообщение
);

-- ============================================================
-- Периодичность кампании
-- ============================================================

CREATE TYPE campaigns.recurrence_type AS ENUM (
    'once',             -- Однократно
    'weekly',           -- Еженедельно
    'monthly',          -- Ежемесячно
    'quarterly',        -- Ежеквартально
    'semi_annual',      -- Раз в полугодие
    'annual'            -- Ежегодно
);

-- ============================================================
-- Статусы кампании
-- ============================================================

CREATE TYPE campaigns.campaign_status AS ENUM (
    'draft',            -- Черновик
    'scheduled',        -- Запланирована
    'active',           -- Активна (идёт рассылка / назначены материалы)
    'completed',        -- Завершена (дедлайн прошёл или все прошли)
    'stopped'           -- Остановлена досрочно кадровиком
);

-- ============================================================
-- Каналы доставки
-- ============================================================

CREATE TYPE campaigns.delivery_channel AS ENUM (
    'sms',
    'email',
    'push'
);

-- ============================================================
-- Кампании рассылок
-- ============================================================

CREATE TABLE campaigns.campaigns (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id       UUID NOT NULL REFERENCES enterprise.enterprises(id),
    title               VARCHAR(500) NOT NULL,
    content_type        campaigns.content_type NOT NULL,

    -- Привязка к контенту
    instruction_version_id UUID REFERENCES content.instruction_versions(id),
    test_id             UUID REFERENCES content.tests(id),
    info_alert_text     TEXT,                     -- Для info_alert / custom_message
    info_alert_attachments JSONB DEFAULT '[]',     -- [{file_url, file_name, mime_type}]

    -- Адресация (комбинируется по ИЛИ, дедупликация на уровне приложения)
    target_all          BOOLEAN NOT NULL DEFAULT FALSE,         -- Всё предприятие
    target_department_ids UUID[] DEFAULT '{}',                  -- Подразделения (+ вложенные)
    target_position_ids UUID[] DEFAULT '{}',                    -- Должности
    target_employee_ids UUID[] DEFAULT '{}',                    -- Конкретные сотрудники
    exclude_employee_ids UUID[] DEFAULT '{}',                   -- Исключения по ФИО
    exclude_passed_test BOOLEAN NOT NULL DEFAULT FALSE,         -- Исключить уже прошедших этот тест
    auto_assign_new     BOOLEAN NOT NULL DEFAULT FALSE,         -- Автоназначение новым сотрудникам

    -- Расписание
    recurrence          campaigns.recurrence_type NOT NULL DEFAULT 'once',
    start_at            TIMESTAMPTZ NOT NULL,                   -- Дата/время старта (в TZ предприятия)
    deadline_days       INT,                                    -- Дедлайн: число дней от назначения
    deadline_date       DATE,                                   -- Или конкретная дата (если deadline_days IS NULL)

    -- Напоминания
    reminder_before_days INT[] DEFAULT '{3,1}',                 -- За N дней до дедлайна
    renotify_after_days INT DEFAULT 3,                          -- Повторное уведомление не открывшим через N дней

    -- Статус и метаданные
    status              campaigns.campaign_status NOT NULL DEFAULT 'draft',
    total_recipients    INT NOT NULL DEFAULT 0,                 -- Итоговое число получателей (рассчитывается перед отправкой)
    created_by          UUID NOT NULL,                          -- auth.users.id
    stopped_at          TIMESTAMPTZ,                            -- Когда остановлена досрочно
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_campaign_deadline CHECK (
        (deadline_days IS NOT NULL AND deadline_date IS NULL) OR
        (deadline_days IS NULL AND deadline_date IS NOT NULL)
    ),
    CONSTRAINT chk_campaign_content CHECK (
        (content_type = 'instruction' AND instruction_version_id IS NOT NULL) OR
        (content_type = 'test' AND test_id IS NOT NULL) OR
        (content_type IN ('info_alert', 'custom_message') AND info_alert_text IS NOT NULL)
    )
);

CREATE INDEX idx_campaigns_enterprise ON campaigns.campaigns(enterprise_id);
CREATE INDEX idx_campaigns_status ON campaigns.campaigns(status);
CREATE INDEX idx_campaigns_start ON campaigns.campaigns(start_at);
CREATE INDEX idx_campaigns_test ON campaigns.campaigns(test_id) WHERE test_id IS NOT NULL;
CREATE INDEX idx_campaigns_instruction ON campaigns.campaigns(instruction_version_id) WHERE instruction_version_id IS NOT NULL;

CREATE TRIGGER trg_campaigns_updated_at
    BEFORE UPDATE ON campaigns.campaigns
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE campaigns.campaigns IS 'Кампании рассылок материалов сотрудникам (п. 4.2.6).';
COMMENT ON COLUMN campaigns.campaigns.target_department_ids IS 'Массив UUID подразделений. Включаются вложенные элементы через materialized_path.';
COMMENT ON COLUMN campaigns.campaigns.auto_assign_new IS 'Если TRUE, новые сотрудники, попадающие под правила адресации, автоматически получают назначение (онбординг).';
COMMENT ON COLUMN campaigns.campaigns.total_recipients IS 'Рассчитывается перед отправкой с учётом дедупликации и исключений. Учитывается в лимите тарифа «Число рассылок в месяц».';

-- ============================================================
-- Назначения материалов сотрудникам
-- ============================================================

CREATE TYPE campaigns.assignment_status AS ENUM (
    'assigned',         -- Назначено, не открыто
    'opened',           -- Открыто (перешёл по ссылке)
    'in_progress',      -- В процессе прохождения
    'completed',        -- Пройдено / подтверждено ознакомление
    'failed',           -- Не прошёл тест (ниже порога)
    'expired',          -- Просрочен дедлайн
    'cancelled'         -- Отменено (сотрудник уволен/архивирован, кампания остановлена)
);

CREATE TABLE campaigns.assignments (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    campaign_id     UUID NOT NULL REFERENCES campaigns.campaigns(id),
    employee_id     UUID NOT NULL REFERENCES hr.employees(id),
    status          campaigns.assignment_status NOT NULL DEFAULT 'assigned',

    -- Даты
    assigned_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    opened_at       TIMESTAMPTZ,
    completed_at    TIMESTAMPTZ,
    deadline_at     TIMESTAMPTZ NOT NULL,

    -- Канал доставки для этого конкретного назначения
    delivery_channel campaigns.delivery_channel,
    delivery_sent_at TIMESTAMPTZ,                -- Когда уведомление отправлено
    renotify_sent_at TIMESTAMPTZ,                -- Когда повторное уведомление отправлено

    -- Для инструкций: способ подтверждения
    acknowledgment_type VARCHAR(20),             -- 'pwa' | 'paper' | 'journal' | 'verbal' | NULL (для тестов)

    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_assignments_campaign ON campaigns.assignments(campaign_id);
CREATE INDEX idx_assignments_employee ON campaigns.assignments(employee_id);
CREATE INDEX idx_assignments_status ON campaigns.assignments(status);
CREATE INDEX idx_assignments_deadline ON campaigns.assignments(deadline_at) WHERE status IN ('assigned', 'opened', 'in_progress');

CREATE TRIGGER trg_assignments_updated_at
    BEFORE UPDATE ON campaigns.assignments
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE campaigns.assignments IS 'Назначения материалов конкретным сотрудникам. Одна запись = один сотрудник × одна кампания (п. 4.2.6, 4.2.7).';
COMMENT ON COLUMN campaigns.assignments.acknowledgment_type IS 'Способ подтверждения ознакомления: pwa=самостоятельно, paper=бумажный лист, journal=журнал, verbal=устный. NULL для тестов.';
COMMENT ON COLUMN campaigns.assignments.deadline_at IS 'Вычисляется как assigned_at + deadline_days или deadline_date из кампании.';

/* 000014_campaigns_attempts_ack.sql */
-- campaigns: Попытки прохождения тестов, подтверждения ознакомления, очная фиксация
-- Пункты ТЗ: 4.2.5 (попытки, баллы), 4.2.7 (PWA, терминал, очное ознакомление, аннулирование)

-- ============================================================
-- Попытки прохождения теста
-- ============================================================

CREATE TYPE campaigns.attempt_result AS ENUM (
    'passed',           -- Пройден (балл >= порога)
    'failed',           -- Не пройден
    'pending_review',   -- Есть открытые ответы «Требует проверки кадровиком»
    'in_progress'       -- Не завершена
);

CREATE TABLE campaigns.test_attempts (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    assignment_id   UUID NOT NULL REFERENCES campaigns.assignments(id),
    test_id         UUID NOT NULL REFERENCES content.tests(id),
    employee_id     UUID NOT NULL REFERENCES hr.employees(id),
    attempt_number  SMALLINT NOT NULL DEFAULT 1,

    -- Результаты
    score_points    NUMERIC(6,2),                 -- Набранные баллы
    max_points      NUMERIC(6,2),                 -- Максимальные баллы
    score_pct       NUMERIC(5,2),                 -- Процент
    result          campaigns.attempt_result,
    passed_threshold BOOLEAN,                     -- TRUE если score_pct >= pass_threshold_pct теста

    -- Тайминг
    started_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at    TIMESTAMPTZ,
    time_spent_sec  INT,                          -- Фактическое время прохождения

    -- Метаданные
    is_extra_attempt BOOLEAN NOT NULL DEFAULT FALSE, -- Предоставлена кадровиком индивидуально
    granted_by      UUID,                         -- auth.users.id кто предоставил доп. попытку

    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_attempt_assignment_number UNIQUE (assignment_id, attempt_number),
    CONSTRAINT chk_attempt_score CHECK (
        (score_points IS NULL AND max_points IS NULL AND score_pct IS NULL) OR
        (score_points IS NOT NULL AND max_points IS NOT NULL AND max_points > 0 AND score_pct BETWEEN 0 AND 100)
    )
);

CREATE INDEX idx_test_attempts_assignment ON campaigns.test_attempts(assignment_id);
CREATE INDEX idx_test_attempts_employee ON campaigns.test_attempts(employee_id);
CREATE INDEX idx_test_attempts_test ON campaigns.test_attempts(test_id);
CREATE INDEX idx_test_attempts_result ON campaigns.test_attempts(result) WHERE result IS NOT NULL;

CREATE TRIGGER trg_test_attempts_updated_at
    BEFORE UPDATE ON campaigns.test_attempts
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE campaigns.test_attempts IS 'Попытки прохождения тестов сотрудниками. Каждая попытка фиксируется отдельно (п. 4.2.5, 4.2.7).';
COMMENT ON COLUMN campaigns.test_attempts.is_extra_attempt IS 'TRUE = дополнительная попытка, предоставленная кадровиком индивидуально из карточки результатов (п. 4.2.5).';

-- ============================================================
-- Ответы на вопросы теста (детализация попытки)
-- ============================================================

CREATE TYPE campaigns.answer_review_status AS ENUM (
    'auto_correct',         -- Автопроверка: правильно
    'auto_incorrect',       -- Автопроверка: неправильно
    'auto_needs_review',    -- Автопроверка: confidence < порога → требует проверки
    'manual_approved',      -- Кадровик подтвердил правильность
    'manual_rejected',      -- Кадровик подтвердил неправильность
    'manual_adjusted'       -- Кадровик изменил балл вручную
);

CREATE TABLE campaigns.test_answers (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    attempt_id          UUID NOT NULL REFERENCES campaigns.test_attempts(id) ON DELETE CASCADE,
    question_id         UUID NOT NULL REFERENCES content.test_questions(id),
    selected_option_ids UUID[],                   -- Для single/multiple_choice
    open_answer_text    TEXT,                     -- Для open_answer
    points_awarded      NUMERIC(4,2),             -- Баллы за этот ответ
    review_status       campaigns.answer_review_status,
    confidence_score    NUMERIC(3,2),             -- Confidence ИИ для open_answer (0.50–0.95)
    reviewer_user_id    UUID,                     -- auth.users.id проверяющего кадровика
    reviewed_at         TIMESTAMPTZ,
    review_comment      TEXT,                     -- Комментарий кадровика к оценке
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_answer_attempt_question UNIQUE (attempt_id, question_id)
);

CREATE INDEX idx_test_answers_attempt ON campaigns.test_answers(attempt_id);
CREATE INDEX idx_test_answers_review ON campaigns.test_answers(review_status) WHERE review_status = 'auto_needs_review';

CREATE TRIGGER trg_test_answers_updated_at
    BEFORE UPDATE ON campaigns.test_answers
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE campaigns.test_answers IS 'Ответы сотрудника на вопросы теста в рамках попытки (п. 4.2.5, 4.2.8).';
COMMENT ON COLUMN campaigns.test_answers.confidence_score IS 'Confidence score ИИ при семантическом сравнении открытого ответа. Ниже порога теста → auto_needs_review (п. 4.2.5).';

-- ============================================================
-- Подтверждения ознакомления с инструкциями
-- ============================================================

CREATE TYPE campaigns.ack_method AS ENUM (
    'pwa',              -- Самостоятельно через PWA
    'paper',            -- Бумажный лист ознакомления с подписью
    'journal',          -- Подпись в журнале инструктажей подразделения
    'verbal'            -- Устный инструктаж (без подписи сотрудника)
);

CREATE TABLE campaigns.acknowledgments (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    assignment_id   UUID NOT NULL REFERENCES campaigns.assignments(id),
    employee_id     UUID NOT NULL REFERENCES hr.employees(id),
    instruction_version_id UUID NOT NULL REFERENCES content.instruction_versions(id),
    campaign_id     UUID REFERENCES campaigns.campaigns(id),  -- Опциональная привязка к кампании

    method          campaigns.ack_method NOT NULL,
    acknowledged_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Для очного ознакомления (paper/journal/verbal)
    fixed_by        UUID,                         -- auth.users.id кадровика
    location        VARCHAR(300),                 -- Место проведения
    responsible_person VARCHAR(300),              -- Ответственный за проведение (обязательно для verbal)
    scan_file_url   TEXT,                         -- Скан подтверждающего документа (обязательно для paper/journal)
    note            TEXT,                         -- Примечание кадровика

    -- Аннулирование
    annulled        BOOLEAN NOT NULL DEFAULT FALSE,
    annulled_at     TIMESTAMPTZ,
    annulled_by     UUID,                         -- auth.users.id
    annulment_reason TEXT,                        -- Причина аннулирования (обязательно)

    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_ack_scan_required CHECK (
        (method IN ('paper', 'journal') AND scan_file_url IS NOT NULL) OR
        (method = 'verbal' AND responsible_person IS NOT NULL) OR
        (method = 'pwa')
    ),
    CONSTRAINT chk_ack_annulment CHECK (
        (annulled = FALSE AND annulled_at IS NULL AND annulled_by IS NULL AND annulment_reason IS NULL) OR
        (annulled = TRUE AND annulled_at IS NOT NULL AND annulled_by IS NOT NULL AND annulment_reason IS NOT NULL)
    )
);

CREATE INDEX idx_ack_assignment ON campaigns.acknowledgments(assignment_id);
CREATE INDEX idx_ack_employee ON campaigns.acknowledgments(employee_id);
CREATE INDEX idx_ack_instruction ON campaigns.acknowledgments(instruction_version_id);
CREATE INDEX idx_ack_campaign ON campaigns.acknowledgments(campaign_id) WHERE campaign_id IS NOT NULL;
CREATE INDEX idx_ack_method ON campaigns.acknowledgments(method);

COMMENT ON TABLE campaigns.acknowledgments IS 'Подтверждения ознакомления с инструкциями. Запись необратима; отмена только через аннулирование (п. 4.2.7).';
COMMENT ON COLUMN campaigns.acknowledgments.method IS 'pwa=самостоятельно, paper=бумажный лист, journal=журнал, verbal=устный инструктаж (п. 4.2.7).';
COMMENT ON COLUMN campaigns.acknowledgments.annulled IS 'Аннулирование сохраняет исходную запись в журнале. Исходная запись остаётся доступной (п. 4.2.7, 4.2.13).';

-- ============================================================
-- Журнал очных ознакомлений (сводный реестр фиксаций)
-- ============================================================

CREATE TABLE campaigns.onsite_acknowledgment_log (
    id              BIGSERIAL PRIMARY KEY,
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    instruction_version_id UUID NOT NULL REFERENCES content.instruction_versions(id),
    campaign_id     UUID REFERENCES campaigns.campaigns(id),
    fixed_by        UUID NOT NULL,                -- auth.users.id
    fixed_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    employee_count  INT NOT NULL,                 -- Число сотрудников в фиксации
    method          campaigns.ack_method NOT NULL,
    location        VARCHAR(300),
    responsible_person VARCHAR(300),
    scan_file_url   TEXT,
    note            TEXT,
    annulled        BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE INDEX idx_onsite_log_enterprise ON campaigns.onsite_acknowledgment_log(enterprise_id, fixed_at DESC);
CREATE INDEX idx_onsite_log_instruction ON campaigns.onsite_acknowledgment_log(instruction_version_id);

COMMENT ON TABLE campaigns.onsite_acknowledgment_log IS 'Журнал очных ознакомлений. Сводный реестр всех ручных фиксаций для быстрого доступа кадровика и админа (п. 4.2.7).';

/* 000015_analytics_appeals.sql */
-- analytics: Апелляции по результатам тестирования
-- Пункты ТЗ: 4.2.5 (апелляция по открытым вопросам), 4.2.8 (рассмотрение, сроки, статусы, решения)

-- ============================================================
-- Статусы апелляции
-- ============================================================

CREATE TYPE analytics.appeal_status AS ENUM (
    'pending',              -- На рассмотрении
    'info_requested',       -- Запрошено пояснение у сотрудника (срок приостановлен)
    'approved',             -- Удовлетворена (балл изменён, статус пересчитан)
    'partially_approved',   -- Удовлетворена частично (балл изменён, статус НЕ пересчитан)
    'rejected'              -- Отклонена (оценка без изменений)
);

-- ============================================================
-- Типы решения по апелляции
-- ============================================================

CREATE TYPE analytics.appeal_decision AS ENUM (
    'approve',              -- Изменить балл + пересчитать итоговый результат и статус
    'partial_approve',      -- Изменить балл без пересмотра итогового статуса
    'reject'                -- Оставить оценку без изменений
);

-- ============================================================
-- Апелляции
-- ============================================================

CREATE TABLE analytics.appeals (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id       UUID NOT NULL REFERENCES enterprise.enterprises(id),
    test_attempt_id     UUID NOT NULL REFERENCES campaigns.test_attempts(id),
    test_answer_id      UUID NOT NULL REFERENCES campaigns.test_answers(id),
    employee_id         UUID NOT NULL REFERENCES hr.employees(id),

    -- Данные апелляции
    appeal_number       VARCHAR(20) NOT NULL,         -- Уникальный номер (генерируется приложением)
    status              analytics.appeal_status NOT NULL DEFAULT 'pending',
    employee_comment    TEXT NOT NULL,                 -- Текст обращения сотрудника
    submitted_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Сроки рассмотрения
    deadline_at         TIMESTAMPTZ NOT NULL,          -- Вычисляется: submitted_at + SLA (рабочие дни)
    paused_at           TIMESTAMPTZ,                   -- Когда запрошено пояснение (срок приостановлен)
    resumed_at          TIMESTAMPTZ,                   -- Когда получено пояснение (срок возобновлён)

    -- Решение кадровика
    decision            analytics.appeal_decision,
    decision_comment    TEXT,                          -- Обоснование решения (обязательно при решении)
    employee_feedback   TEXT,                          -- Комментарий сотруднику (отображается в PWA)
    resolved_by         UUID,                          -- auth.users.id
    resolved_at         TIMESTAMPTZ,

    -- Пересчёт баллов (для approve / partial_approve)
    original_points     NUMERIC(4,2),                  -- Баллы до апелляции
    new_points          NUMERIC(4,2),                  -- Баллы после апелляции
    original_result     campaigns.attempt_result,      -- Результат до апелляции
    new_result          campaigns.attempt_result,      -- Результат после апелляции (только для approve)

    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_appeal_number UNIQUE (enterprise_id, appeal_number),
    CONSTRAINT chk_appeal_decision CHECK (
        (status IN ('pending', 'info_requested') AND decision IS NULL AND resolved_by IS NULL AND resolved_at IS NULL) OR
        (status IN ('approved', 'partially_approved', 'rejected') AND decision IS NOT NULL AND resolved_by IS NOT NULL AND resolved_at IS NOT NULL)
    ),
    CONSTRAINT chk_appeal_pause CHECK (
        (paused_at IS NULL AND resumed_at IS NULL) OR
        (paused_at IS NOT NULL AND resumed_at IS NOT NULL AND resumed_at > paused_at)
    )
);

CREATE INDEX idx_appeals_enterprise ON analytics.appeals(enterprise_id);
CREATE INDEX idx_appeals_attempt ON analytics.appeals(test_attempt_id);
CREATE INDEX idx_appeals_employee ON analytics.appeals(employee_id);
CREATE INDEX idx_appeals_status ON analytics.appeals(status);
CREATE INDEX idx_appeals_deadline ON analytics.appeals(deadline_at) WHERE status IN ('pending', 'info_requested');

CREATE TRIGGER trg_appeals_updated_at
    BEFORE UPDATE ON analytics.appeals
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE analytics.appeals IS 'Апелляции сотрудников по результатам открытых вопросов теста (п. 4.2.5, 4.2.8).';
COMMENT ON COLUMN analytics.appeals.deadline_at IS 'Срок рассмотрения: submitted_at + SLA в рабочих днях. Приостанавливается при info_requested.';
COMMENT ON COLUMN analytics.appeals.decision IS 'approve=пересчёт балла+статуса, partial_approve=только балл, reject=без изменений (п. 4.2.8).';
COMMENT ON COLUMN analytics.appeals.employee_feedback IS 'Комментарий кадровика сотруднику. Отображается в инбоксе PWA (п. 4.2.8).';

-- ============================================================
-- История событий апелляции (хронология)
-- ============================================================

CREATE TYPE analytics.appeal_event_type AS ENUM (
    'submitted',            -- Подана сотрудником
    'info_requested',       -- Кадровик запросил пояснение
    'info_provided',        -- Сотрудник предоставил пояснение
    'resolved',             -- Принято решение
    'question_flagged'      -- Вопрос направлен на актуализацию в редактор теста
);

CREATE TABLE analytics.appeal_events (
    id              BIGSERIAL PRIMARY KEY,
    appeal_id       UUID NOT NULL REFERENCES analytics.appeals(id) ON DELETE CASCADE,
    event_type      analytics.appeal_event_type NOT NULL,
    actor_user_id   UUID,                             -- NULL для событий от сотрудника (PWA)
    details         JSONB,                            -- Контекст: текст пояснения, решение, причина флаггинга
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_appeal_events_appeal ON analytics.appeal_events(appeal_id, created_at);

COMMENT ON TABLE analytics.appeal_events IS 'Хронология событий по апелляции. Используется для отображения истории в карточке апелляции (п. 4.2.8).';

/* 000016_analytics_escalations.sql */
-- analytics: Эскалации руководителю подразделения при массовом игнорировании
-- Пункты ТЗ: 4.2.8 (параметры эскалации, порог, адресаты, периодичность, история изменений)

-- ============================================================
-- Параметры эскалации (на уровне предприятия)
-- ============================================================

CREATE TABLE analytics.escalation_settings (
    enterprise_id           UUID PRIMARY KEY REFERENCES enterprise.enterprises(id),
    threshold_pct           SMALLINT NOT NULL DEFAULT 30,       -- Доля игнорирующих, % (10–100)
    ignore_days             SMALLINT NOT NULL DEFAULT 3,        -- Дней для признания игнорирования (1–14)
    recipient_head          BOOLEAN NOT NULL DEFAULT TRUE,      -- Руководитель подразделения
    recipient_campaign_author BOOLEAN NOT NULL DEFAULT TRUE,    -- Кадровик-автор рассылки
    recipient_admin         BOOLEAN NOT NULL DEFAULT TRUE,      -- Администратор предприятия
    extra_email             VARCHAR(255),                       -- Доп. получатель по email
    check_time              TIME NOT NULL DEFAULT '09:00:00',   -- Ежедневное время проверки
    updated_by              UUID NOT NULL,                      -- auth.users.id (только enterprise_admin)
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_escalation_threshold CHECK (threshold_pct BETWEEN 10 AND 100),
    CONSTRAINT chk_escalation_ignore_days CHECK (ignore_days BETWEEN 1 AND 14)
);

COMMENT ON TABLE analytics.escalation_settings IS 'Параметры эскалации на уровне предприятия. Изменяет только администратор (п. 4.2.8).';
COMMENT ON COLUMN analytics.escalation_settings.threshold_pct IS 'Доля сотрудников подразделения, не открывших ссылку. По умолчанию 30% (п. 4.2.8).';
COMMENT ON COLUMN analytics.escalation_settings.ignore_days IS 'Число дней с момента назначения для признания игнорирования. По умолчанию 3 дня (п. 4.2.8).';
COMMENT ON COLUMN analytics.escalation_settings.check_time IS 'Ежедневное время проверки порога. Повторная эскалация по одной кампании ≤1 раза в сутки (п. 4.2.8).';

-- ============================================================
-- История изменений параметров эскалации
-- ============================================================

CREATE TABLE analytics.escalation_settings_history (
    id              BIGSERIAL PRIMARY KEY,
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    changed_by      UUID NOT NULL,                    -- auth.users.id
    field_name      VARCHAR(50) NOT NULL,
    old_value       TEXT,
    new_value       TEXT,
    changed_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_esc_settings_history_ent ON analytics.escalation_settings_history(enterprise_id, changed_at DESC);

COMMENT ON TABLE analytics.escalation_settings_history IS 'История изменений параметров эскалации. Каждое изменение фиксируется с указанием прежнего значения (п. 4.2.8, 4.2.13).';

-- ============================================================
-- Лог отправленных эскалаций
-- ============================================================

CREATE TABLE analytics.escalation_log (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    campaign_id     UUID NOT NULL REFERENCES campaigns.campaigns(id),
    department_id   UUID NOT NULL REFERENCES hr.departments(id),
    total_assigned  INT NOT NULL,                     -- Всего назначено в подразделении
    total_ignoring  INT NOT NULL,                     -- Не открыли ссылку
    ignore_pct      NUMERIC(5,2) NOT NULL,            -- Процент игнорирующих
    threshold_pct   SMALLINT NOT NULL,                -- Порог на момент отправки
    sent_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    recipients      JSONB NOT NULL DEFAULT '[]',      -- [{role, user_id/email, channel}]

    CONSTRAINT chk_escalation_log_pct CHECK (ignore_pct >= 0 AND ignore_pct <= 100)
);

CREATE INDEX idx_esc_log_enterprise ON analytics.escalation_log(enterprise_id, sent_at DESC);
CREATE INDEX idx_esc_log_campaign ON analytics.escalation_log(campaign_id, sent_at DESC);
CREATE INDEX idx_esc_log_department ON analytics.escalation_log(department_id, sent_at DESC);

COMMENT ON TABLE analytics.escalation_log IS 'Лог отправленных эскалаций. Одна запись = одна эскалация по одному подразделению в одной кампании (п. 4.2.8).';
COMMENT ON COLUMN analytics.escalation_log.recipients IS 'JSONB-массив получателей: [{"role":"department_head","user_id":"...","channel":"email"}, ...]';
COMMENT ON COLUMN analytics.escalation_log.threshold_pct IS 'Порог на момент отправки. Фиксируется для аудита, даже если настройки позже изменены.';

/* 000017_analytics_notifications_exports.sql */
-- analytics: Уведомления (центр уведомлений кадровика) и экспорт отчётов
-- Пункты ТЗ: 4.2.8 (экспорт, шаблоны, фоновая генерация), 4.2.9 (триггеры, центр уведомлений, быстрые действия)

-- ============================================================
-- Типы уведомлений
-- ============================================================

CREATE TYPE analytics.notification_type AS ENUM (
    'escalation',               -- Эскалация руководителю
    'appeal_submitted',         -- Поступила апелляция
    'appeal_deadline_soon',     -- Срок рассмотрения апелляции истекает
    'open_answer_review',       -- Открытый ответ требует проверки
    'employee_failed_test',     -- Сотрудник не прошёл тест
    'employee_missed_deadline', -- Сотрудник просрочил дедлайн
    'campaign_completed',       -- Кампания завершена (сводная статистика)
    'note_reminder',            -- Напоминание по заметке кадровика
    'export_ready',             -- Отчёт готов к скачиванию
    'export_deleted',           -- Срок хранения отчёта истёк
    'assignment_new',           -- Новое назначение (для сотрудника в PWA)
    'assignment_reminder',      -- Напоминание о дедлайне (для сотрудника)
    'assignment_overdue',       -- Просрочен дедлайн (для сотрудника)
    'appeal_resolved'           -- Решение по апелляции (для сотрудника)
);

-- ============================================================
-- Целевая роль уведомления
-- ============================================================

CREATE TYPE analytics.notification_target AS ENUM (
    'hr_specialist',            -- Кадровик
    'enterprise_admin',         -- Администратор предприятия
    'department_head',          -- Руководитель подразделения
    'employee'                  -- Сотрудник (PWA)
);

-- ============================================================
-- Уведомления
-- ============================================================

CREATE TABLE analytics.notifications (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    target_role     analytics.notification_target NOT NULL,
    target_user_id  UUID,                             -- auth.users.id или hr.employees.id (для employee)
    notification_type analytics.notification_type NOT NULL,
    title           VARCHAR(500) NOT NULL,
    body            TEXT NOT NULL,
    is_read         BOOLEAN NOT NULL DEFAULT FALSE,
    related_entity_type VARCHAR(50),                  -- 'campaign', 'appeal', 'test_attempt', 'note', 'export_job'
    related_entity_id UUID,
    quick_actions   JSONB DEFAULT '[]',               -- [{action, label, params}] — быстрые действия из карточки
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    read_at         TIMESTAMPTZ,
    expires_at      TIMESTAMPTZ NOT NULL,             -- created_at + 90 дней (автоудаление)

    CONSTRAINT chk_notification_expiry CHECK (expires_at > created_at)
);

CREATE INDEX idx_notifications_target ON analytics.notifications(target_user_id, is_read, created_at DESC);
CREATE INDEX idx_notifications_enterprise ON analytics.notifications(enterprise_id, notification_type, created_at DESC);
CREATE INDEX idx_notifications_cleanup ON analytics.notifications(expires_at) WHERE is_read = TRUE;

COMMENT ON TABLE analytics.notifications IS 'Центр уведомлений. Хранятся 90 дней, затем удаляются автоматически (п. 4.2.9).';
COMMENT ON COLUMN analytics.notifications.quick_actions IS 'JSONB-массив быстрых действий: [{"action":"provide_attempt","label":"Предоставить попытку","params":{"attempt_id":"..."}}] (п. 4.2.9).';
COMMENT ON COLUMN analytics.notifications.expires_at IS 'Дата автоудаления уведомления. Рассчитывается как created_at + 90 дней (п. 4.2.9).';

-- ============================================================
-- Экспорт отчётов
-- ============================================================

CREATE TYPE analytics.export_format AS ENUM ('xlsx', 'pdf');

CREATE TYPE analytics.export_report_type AS ENUM (
    'test_results',             -- Реестр тестирований и ответов
    'acknowledgments',          -- Реестр ознакомлений с инструкциями
    'dashboard'                 -- Дашборд аналитики
);

CREATE TYPE analytics.export_status AS ENUM (
    'pending',                  -- Формируется
    'ready',                    -- Готов к скачиванию
    'failed',                   -- Ошибка формирования
    'expired'                   -- Срок хранения истёк (30 дней)
);

CREATE TABLE analytics.export_jobs (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    report_type     analytics.export_report_type NOT NULL,
    format          analytics.export_format NOT NULL,
    filters         JSONB NOT NULL DEFAULT '{}',      -- Параметры отбора данных
    columns         JSONB NOT NULL DEFAULT '[]',      -- Состав колонок (порядок фиксирован, см. п. 4.2.8)
    status          analytics.export_status NOT NULL DEFAULT 'pending',
    file_url        TEXT,                             -- Путь к сформированному файлу
    file_size_bytes BIGINT,
    row_count       INT,                              -- Число строк в отчёте
    error_message   TEXT,                             -- Описание ошибки при status='failed'
    template_name   VARCHAR(200),                     -- Имя сохранённого шаблона (опционально)
    requested_by    UUID NOT NULL,                    -- auth.users.id
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at    TIMESTAMPTZ,
    expires_at      TIMESTAMPTZ,                      -- completed_at + 30 дней

    CONSTRAINT chk_export_file CHECK (
        (status = 'ready' AND file_url IS NOT NULL AND file_size_bytes IS NOT NULL AND completed_at IS NOT NULL AND expires_at IS NOT NULL) OR
        (status = 'failed' AND error_message IS NOT NULL) OR
        (status IN ('pending', 'expired'))
    )
);

CREATE INDEX idx_export_jobs_enterprise ON analytics.export_jobs(enterprise_id, created_at DESC);
CREATE INDEX idx_export_jobs_requester ON analytics.export_jobs(requested_by, created_at DESC);
CREATE INDEX idx_export_jobs_cleanup ON analytics.export_jobs(expires_at) WHERE status = 'ready';

COMMENT ON TABLE analytics.export_jobs IS 'Задания на формирование отчётов. >20000 строк → фоновая генерация. Файлы хранятся 30 дней (п. 4.2.8).';
COMMENT ON COLUMN analytics.export_jobs.columns IS 'JSONB-массив выбранных колонок. Порядок фиксирован системой, пользователь управляет только составом (п. 4.2.8).';
COMMENT ON COLUMN analytics.export_jobs.template_name IS 'Имя сохранённого шаблона экспорта. Шаблон не содержит данных, только комбинацию параметров (п. 4.2.8).';

-- ============================================================
-- Шаблоны экспорта отчётов
-- ============================================================

CREATE TABLE analytics.export_templates (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    name            VARCHAR(200) NOT NULL,
    report_type     analytics.export_report_type NOT NULL,
    format          analytics.export_format NOT NULL,
    filters         JSONB NOT NULL DEFAULT '{}',
    columns         JSONB NOT NULL DEFAULT '[]',
    created_by      UUID NOT NULL,                    -- auth.users.id
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_export_template_name UNIQUE (enterprise_id, name)
);

CREATE INDEX idx_export_templates_enterprise ON analytics.export_templates(enterprise_id);

CREATE TRIGGER trg_export_templates_updated_at
    BEFORE UPDATE ON analytics.export_templates
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE analytics.export_templates IS 'Шаблоны экспорта отчётов. Сохраняют комбинацию параметров без данных. Доступны всем кадровикам (п. 4.2.8).';

/* 000018_default_tariffs.sql */
-- 000018_default_tariffs.sql
-- enterprise: начальные данные для тарифных планов

INSERT INTO enterprise.tariffs (id, name, max_employees, max_storage_mb, max_campaigns_per_month, max_ai_generations, period_months, price_rub, is_trial, is_active)
VALUES (
    '00000000-0000-0000-0000-000000000001',
    'Пробный',
    10,
    1024,
    10,
    0,
    1,
    0,
    TRUE,
    TRUE
)
ON CONFLICT (id) DO NOTHING;


/* 000019_add_log_reg_org.sql */
ALTER TYPE auth.audit_action_type ADD VALUE 'enterprise_registered';

/* 000020_fix_audit_actions_and_user_links.sql */
-- Исправление расхождений между кодом и схемой БД.
-- Пункты ТЗ: 4.2.1 (профиль, пользователи и роли), 4.2.13 (журнал операций)
--
-- ВАЖНО: переименуйте файл на следующий свободный номер ПОСЛЕ миграций,
-- создающих hr.employees и hr.positions — здесь есть FK на hr.employees.
--
-- ВАЖНО: ALTER TYPE ... ADD VALUE требует PostgreSQL >= 12, так как весь
-- файл выполняется одним Exec (неявная транзакция). Новые значения ENUM
-- в этом же файле НЕ используются — это обязательное условие.

-- ============================================================
-- 1. Недостающие значения auth.audit_action_type
-- ============================================================
-- Сервис регистрации пишет 'enterprise_registered', которого нет в ENUM,
-- из-за чего INSERT в auth.audit_log падает и вся транзакция регистрации
-- предприятия откатывается.

ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'enterprise_registered';
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'enterprise_profile_updated';
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'enterprise_settings_updated';
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'enterprise_logo_updated';
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'bank_details_created';

-- ============================================================
-- 2. Связь учётной записи с карточкой сотрудника
-- ============================================================
-- В auth.users нет поля с ФИО (и не должно быть — это ПДн, они живут
-- в hr.employees). Список «Пользователи и роли» показывает ФИО, поэтому
-- нужна явная связь. Для приглашённых пользователей карточки ещё нет —
-- поле nullable, в UI показывается email.

ALTER TABLE auth.users ADD COLUMN IF NOT EXISTS employee_id UUID;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_users_employee'
    ) THEN
        ALTER TABLE auth.users
            ADD CONSTRAINT fk_users_employee
            FOREIGN KEY (employee_id) REFERENCES hr.employees(id);
    END IF;
END $$;

-- Одна карточка сотрудника — не более одной учётной записи.
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_employee
    ON auth.users(employee_id) WHERE employee_id IS NOT NULL;

COMMENT ON COLUMN auth.users.employee_id IS
    'Карточка сотрудника (ФИО, телефон). NULL для приглашённых, у кого карточка ещё не заведена.';

-- ============================================================
-- 3. Отложенные внешние ключи
-- ============================================================
-- В 000003 и 000004 FK помечены как «добавится после создания таблиц»,
-- но добавлены так и не были — целостность не гарантируется.

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_users_enterprise') THEN
        ALTER TABLE auth.users
            ADD CONSTRAINT fk_users_enterprise
            FOREIGN KEY (enterprise_id) REFERENCES enterprise.enterprises(id);
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_users_department') THEN
        ALTER TABLE auth.users
            ADD CONSTRAINT fk_users_department
            FOREIGN KEY (department_id) REFERENCES hr.departments(id);
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_otp_enterprise') THEN
        ALTER TABLE auth.otp_codes
            ADD CONSTRAINT fk_otp_enterprise
            FOREIGN KEY (enterprise_id) REFERENCES enterprise.enterprises(id);
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_departments_head_user') THEN
        ALTER TABLE hr.departments
            ADD CONSTRAINT fk_departments_head_user
            FOREIGN KEY (head_user_id) REFERENCES auth.users(id);
    END IF;
END $$;


/* 000021_drop_duplicate_department_head_fk.sql */
-- Удаление дублирующего внешнего ключа на hr.departments.head_user_id.
--
-- Ограничение с тем же смыслом создано в 000009 под именем fk_department_head.
-- В 000020 оно было добавлено повторно под именем fk_departments_head_user:
-- DO-блок проверял существование по другому имени и не увидел уже созданное.
-- Функционально дубликат безвреден, но удваивает проверку ссылочной
-- целостности при каждой вставке/обновлении подразделения.

ALTER TABLE hr.departments DROP CONSTRAINT IF EXISTS fk_departments_head_user;


/* 000022_platform_operators.sql */
-- platform: учётные записи оператора платформы (разработчика/владельца продукта)
--
-- Операторы намеренно вынесены из auth.users:
--   * auth.users.enterprise_id объявлен NOT NULL и имеет FK на
--     enterprise.enterprises — оператор не принадлежит ни одному предприятию;
--   * ошибка в арендаторском коде (забытый фильтр по enterprise_id) не должна
--     давать доступ к учётке, способной удалить предприятие целиком;
--   * удаление данных предприятия по 152-ФЗ не должно задевать учётки
--     разработчиков, и наоборот.

CREATE SCHEMA IF NOT EXISTS platform;

COMMENT ON SCHEMA platform IS 'Администрирование продукта: операторы платформы, надарендаторские операции';

-- ============================================================
-- Роли оператора
-- ============================================================

CREATE TYPE platform.operator_role AS ENUM (
    'superadmin',   -- всё, включая удаление предприятий
    'support',      -- просмотр и помощь, без разрушающих операций
    'readonly'      -- только чтение
);

-- ============================================================
-- Операторы платформы
-- ============================================================

CREATE TABLE platform.operators (
    id                   UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    email                VARCHAR(255) NOT NULL UNIQUE,
    password_hash        VARCHAR(255) NOT NULL,
    full_name            VARCHAR(300),
    role                 platform.operator_role NOT NULL DEFAULT 'superadmin',
    is_active            BOOLEAN NOT NULL DEFAULT TRUE,
    must_change_password BOOLEAN NOT NULL DEFAULT FALSE,
    failed_attempts      INT NOT NULL DEFAULT 0,
    blocked_until        TIMESTAMPTZ,
    last_login_at        TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_operators_email ON platform.operators(email);

CREATE TRIGGER trg_operators_updated_at
    BEFORE UPDATE ON platform.operators
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE platform.operators IS
    'Учётные записи оператора платформы. Первая создаётся через экран /admin, пока таблица пуста.';
COMMENT ON COLUMN platform.operators.must_change_password IS
    'Задел на выдачу временных паролей: пока TRUE, доступ ограничивается сменой пароля.';

-- ============================================================
-- Журнал действий оператора
-- ============================================================
-- Отдельный от auth.audit_log: там enterprise_id объявлен NOT NULL,
-- а часть действий оператора не относится к конкретному предприятию.

CREATE TABLE platform.audit_log (
    id            BIGSERIAL PRIMARY KEY,
    operator_id   UUID REFERENCES platform.operators(id),
    action        VARCHAR(60) NOT NULL,
    entity_type   VARCHAR(50),
    entity_id     UUID,
    enterprise_id UUID,              -- без FK: запись должна пережить удаление предприятия
    details       JSONB,
    ip_address    INET,
    user_agent    TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_platform_audit_time ON platform.audit_log(created_at DESC);
CREATE INDEX idx_platform_audit_operator ON platform.audit_log(operator_id, created_at DESC);
CREATE INDEX idx_platform_audit_enterprise ON platform.audit_log(enterprise_id, created_at DESC)
    WHERE enterprise_id IS NOT NULL;

COMMENT ON TABLE platform.audit_log IS
    'Журнал надарендаторских действий. enterprise_id без внешнего ключа: записи об удалении предприятия должны сохраняться после его удаления.';
COMMENT ON COLUMN platform.audit_log.entity_id IS
    'Идентификатор затронутой сущности. FK отсутствует — сущность может быть уже удалена.';


/* 000023_platform_settings_registry.sql */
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


/* 000024_platform_settings_storage.sql */
-- platform: настройки хранилища
-- Пункты ТЗ: 4.2.1 (хранилище), 4.2.11 (тарифы и лимиты)

-- Добавляем настройку корня хранилища файлов
INSERT INTO platform.settings (
    key, 
    value, 
    category, 
    label, 
    description, 
    value_type, 
    is_secret, 
    sort_order
) VALUES (
    'storage.root',
    NULL,
    'storage',
    'Корень хранилища файлов',
    'Абсолютный путь к каталогу на сервере, в котором будут храниться файлы предприятий. Если не задан, используется ~/BBS-APTCMS/storage. Смена пути при наличии файлов будет запрещена (ограничение появится вместе с модулем хранения).',
    'string',
    FALSE,
    10
)
ON CONFLICT (key) DO NOTHING;

/* 000025_billing_documents_files.sql */
-- enterprise: расширение таблицы billing_documents для функционала ТЗ 4.2.11

-- Добавляем колонки, необходимые для хранения файлов
ALTER TABLE enterprise.billing_documents 
ADD COLUMN file_name VARCHAR(500),
ADD COLUMN file_size_bytes BIGINT,
ADD COLUMN subscription_period_ends DATE;

-- Добавляем CHECK-ограничение для file_size_bytes
ALTER TABLE enterprise.billing_documents 
ADD CONSTRAINT chk_file_size_bytes CHECK (file_size_bytes IS NULL OR file_size_bytes > 0);

-- Уникальный частичный индекс для идемпотентности автосчёта
CREATE UNIQUE INDEX idx_billing_docs_auto_invoice_uniq 
ON enterprise.billing_documents(enterprise_id, subscription_period_ends) 
WHERE doc_type = 'invoice' AND is_auto_generated = TRUE;

-- Таблица истории изменений документов
CREATE TABLE enterprise.billing_documents_history (
    id              BIGSERIAL PRIMARY KEY,
    document_id     UUID NOT NULL REFERENCES enterprise.billing_documents(id) ON DELETE CASCADE,
    changed_by      UUID,                       -- auth.users.id (NULL для системных)
    action          VARCHAR(30) NOT NULL,      -- 'created', 'file_uploaded', 'file_replaced', 
                                               -- 'status_changed', 'comment_changed', 'linked', 'unlinked'
    field_name      VARCHAR(50),               -- для конкретного изменённого поля
    old_value       TEXT,                      -- предыдущее значение
    new_value       TEXT,                      -- новое значение
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_billing_docs_hist_document ON enterprise.billing_documents_history(document_id, created_at DESC);

COMMENT ON TABLE enterprise.billing_documents_history IS 'История изменений финансовых документов (п. 4.2.11).';

-- Добавляем новое значение в перечисление типов аудита
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'billing_doc_deleted';

/* 000026_billing_supplier_settings.sql */
-- platform: настройки поставщика для формирования счётов

-- Добавляем настройки поставщика для автосчёта
INSERT INTO platform.settings (
    key, 
    value, 
    category, 
    label, 
    description, 
    value_type, 
    is_secret, 
    sort_order
) VALUES 
('billing.supplier.name', NULL, 'billing', 'Поставщик: наименование', 'Наименование юридического лица, выставляющего счёт', 'string', FALSE, 10),
('billing.supplier.inn', NULL, 'billing', 'Поставщик: ИНН', 'ИНН поставщика (для счётов)', 'string', FALSE, 20),
('billing.supplier.kpp', NULL, 'billing', 'Поставщик: КПП', 'КПП поставщика (для счётов)', 'string', FALSE, 30),
('billing.supplier.bank_name', NULL, 'billing', 'Поставщик: банк', 'Наименование банка поставщика', 'string', FALSE, 40),
('billing.supplier.bik', NULL, 'billing', 'Поставщик: БИК', 'БИК банка поставщика', 'string', FALSE, 50),
('billing.supplier.account', NULL, 'billing', 'Поставщик: расчётный счёт', 'Номер расчётного счёта поставщика', 'string', FALSE, 60),
('billing.supplier.corr_account', NULL, 'billing', 'Поставщик: корр. счёт', 'Номер корреспондентского счёта банка', 'string', FALSE, 70),
('billing.supplier.vat', 'Без НДС', 'billing', 'Поставщик: НДС', 'Текстовая строка по НДС (например, "Без НДС", "НДС 20%", и т.п.)', 'string', FALSE, 80)
ON CONFLICT (key) DO NOTHING;

-- Добавляем константу для новой категории в settings
-- (в Go-коде добавим константу KEY_BILLING_SUPPLIER_NAME и т.д.)

/* 000027_audit_billing_actions.sql */
-- Дополнительные значения auth.audit_action_type для биллинг-документов.
--
-- Сервис создания финансового документа (enterprise.CreateBillingDocument) пишет
-- в auth.audit_log действие 'billing_document_created'. Этого значения не было
-- в ENUM auth.audit_action_type, из-за чего INSERT в auth.audit_log падал,
-- транзакция создания документа оказывалась в состоянии отката, а commit
-- завершался ошибкой «commit unexpectedly resulted in rollback».
--
-- ВАЖНО: ALTER TYPE ... ADD VALUE нельзя выполнять внутри одной транзакции
-- с другими операторами (PostgreSQL, P0002), поэтому файл изолирован.

ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'billing_document_created';

