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