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