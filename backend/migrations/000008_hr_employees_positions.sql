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