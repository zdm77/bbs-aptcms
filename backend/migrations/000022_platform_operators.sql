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
