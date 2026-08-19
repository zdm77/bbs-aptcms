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