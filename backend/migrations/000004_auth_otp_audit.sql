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