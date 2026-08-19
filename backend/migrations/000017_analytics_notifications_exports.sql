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