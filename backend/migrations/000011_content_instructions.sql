-- content: Инструкции (ИИ-конструктор), версии, шаблоны
-- Пункты ТЗ: 4.2.4 (типы, режимы, разделы, версионность, жизненный цикл, шаблоны, лимиты)

-- ============================================================
-- Типы и режимы инструкций
-- ============================================================

CREATE TYPE content.instruction_type AS ENUM (
    'introductory',       -- Вводная по предприятию
    'worksite',           -- По производственному участку
    'equipment',          -- По оборудованию / станку / машине
    'safety',             -- По технике безопасности
    'fire_safety'         -- По пожарной безопасности
);

CREATE TYPE content.instruction_mode AS ENUM (
    'brief',              -- Краткая (1–3 страницы, тезисы)
    'full'                -- Полная (подробный документ с разделами)
);

CREATE TYPE content.instruction_status AS ENUM (
    'draft',              -- Черновик
    'review',             -- На проверке
    'published',          -- Опубликована (доступна для рассылки и генерации тестов)
    'archived'            -- В архиве (скрыта из выбора, история сохранена)
);

-- ============================================================
-- Шаблоны инструкций
-- ============================================================

CREATE TABLE content.instruction_templates (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    name            VARCHAR(300) NOT NULL,
    instruction_type content.instruction_type NOT NULL,
    mode            content.instruction_mode NOT NULL,
    sections        JSONB NOT NULL DEFAULT '[]',  -- Массив выбранных разделов
    source_doc_ids  UUID[] NOT NULL DEFAULT '{}', -- Массив ID документов-источников
    created_by      UUID NOT NULL,                -- auth.users.id
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_instr_templates_enterprise ON content.instruction_templates(enterprise_id);

CREATE TRIGGER trg_instr_templates_updated_at
    BEFORE UPDATE ON content.instruction_templates
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE content.instruction_templates IS 'Шаблоны параметров генерации инструкций. Не содержат текст, только pre-fill формы (п. 4.2.4).';
COMMENT ON COLUMN content.instruction_templates.sections IS 'JSONB-массив выбранных разделов: ["purpose", "safety_requirements", "work_procedure", "emergency_actions", "source_diagrams"]';
COMMENT ON COLUMN content.instruction_templates.source_doc_ids IS 'Массив UUID документов базы знаний, выбранных как источники генерации.';

-- ============================================================
-- Инструкции
-- ============================================================

CREATE TABLE content.instructions (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    template_id     UUID REFERENCES content.instruction_templates(id),
    title           VARCHAR(500) NOT NULL,
    instruction_type content.instruction_type NOT NULL,
    mode            content.instruction_mode NOT NULL,
    language        VARCHAR(10) NOT NULL DEFAULT 'ru', -- Язык контента (не переводится при смене UI-языка)
    department_id   UUID REFERENCES hr.departments(id), -- Привязка к подразделению/участку
    equipment_name  VARCHAR(300),                       -- Название оборудования (если type=equipment)
    sections        JSONB NOT NULL DEFAULT '[]',
    status          content.instruction_status NOT NULL DEFAULT 'draft',
    current_version INT NOT NULL DEFAULT 0,             -- 0 = черновик без опубликованных версий
    ai_generations_used INT NOT NULL DEFAULT 0,         -- Счётчик генераций для этого документа
    created_by      UUID NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_instructions_enterprise ON content.instructions(enterprise_id);
CREATE INDEX idx_instructions_status ON content.instructions(status);
CREATE INDEX idx_instructions_department ON content.instructions(department_id) WHERE department_id IS NOT NULL;
CREATE INDEX idx_instructions_type ON content.instructions(instruction_type);

CREATE TRIGGER trg_instructions_updated_at
    BEFORE UPDATE ON content.instructions
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE content.instructions IS 'Инструкции, сгенерированные через ИИ-конструктор. Каждая публикация создаёт новую версию (п. 4.2.4).';
COMMENT ON COLUMN content.instructions.current_version IS 'Номер последней опубликованной версии. 0 = нет опубликованных версий (черновик).';
COMMENT ON COLUMN content.instructions.language IS 'Язык контента инструкции. Не меняется автоматически при смене языка интерфейса предприятия.';

-- ============================================================
-- Версии инструкций
-- ============================================================

CREATE TABLE content.instruction_versions (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    instruction_id  UUID NOT NULL REFERENCES content.instructions(id),
    version         INT NOT NULL,                   -- v1, v2, v3...
    content_html    TEXT NOT NULL,                  -- HTML-контент инструкции
    content_pdf_url TEXT,                           -- Ссылка на PDF-версию
    source_refs     JSONB NOT NULL DEFAULT '[]',    -- Ссылки на источники: [{doc_id, chunk_id, page, text_snippet}]
    published_by    UUID NOT NULL,                  -- auth.users.id
    published_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_instruction_version UNIQUE (instruction_id, version)
);

CREATE INDEX idx_instr_versions_instruction ON content.instruction_versions(instruction_id, version DESC);

COMMENT ON TABLE content.instruction_versions IS 'Версии инструкций. Каждая публикация = новая запись. Ранее разосланные версии сохраняются (п. 4.2.4).';
COMMENT ON COLUMN content.instruction_versions.source_refs IS 'JSONB-массив ссылок на фрагменты источников для прослеживаемости: [{kb_document_id, kb_chunk_id, source_page, text_snippet}]';

-- ============================================================
-- Лог использования ИИ-генераций (для контроля лимитов тарифа)
-- ============================================================

CREATE TABLE content.ai_generation_log (
    id              BIGSERIAL PRIMARY KEY,
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    user_id         UUID NOT NULL,                  -- auth.users.id
    generation_type VARCHAR(20) NOT NULL,            -- 'instruction' | 'test'
    entity_id       UUID,                           -- instruction_id или test_id
    template_id     UUID,                           -- Если использовался шаблон
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_ai_gen_log_enterprise_month ON content.ai_generation_log(enterprise_id, created_at);

COMMENT ON TABLE content.ai_generation_log IS 'Лог всех ИИ-генераций для контроля лимитов тарифа (п. 4.2.1, 4.2.4, 4.2.5).';
COMMENT ON COLUMN content.ai_generation_log.generation_type IS 'instruction = генерация инструкции, test = генерация теста.';