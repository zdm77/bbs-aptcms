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