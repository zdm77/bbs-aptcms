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