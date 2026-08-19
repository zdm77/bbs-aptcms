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