-- content: База знаний предприятия (источники для ИИ-генерации)
-- Пункты ТЗ: 4.2.4 (загрузка, категории, OCR, индексация, статусы), 4.4 (RAG), 4.2.10 (форматы файлов)
-- ВНИМАНИЕ: Данная версия НЕ использует pgvector. Векторные эмбеддинги хранятся как TEXT/JSONB
-- и обрабатываются внешним сервисом или приложением. Индексация выполняется на уровне приложения.

-- ============================================================
-- Категории документов базы знаний
-- ============================================================

CREATE TYPE content.kb_category AS ENUM (
    'equipment',          -- Оборудование
    'machinery',          -- Машины и спецтехника
    'safety',             -- Техника безопасности
    'fire_safety',        -- Пожарная безопасность
    'regulatory'          -- Нормативный документ (ГОСТ, СНиП и т.д.)
);

-- ============================================================
-- Статусы обработки документа
-- ============================================================

CREATE TYPE content.kb_doc_status AS ENUM (
    'uploaded',           -- Загружен, ожидает обработки
    'processing',         -- Распознавание / извлечение текста
    'indexed',            -- Проиндексирован, доступен как источник генерации
    'error'               -- Ошибка обработки
);

-- ============================================================
-- Документы базы знаний
-- ============================================================

CREATE TABLE content.kb_documents (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    title           VARCHAR(500) NOT NULL,
    category        content.kb_category NOT NULL,
    file_url        TEXT NOT NULL,                -- Путь в файловом хранилище
    file_name       VARCHAR(500) NOT NULL,
    file_size_bytes BIGINT NOT NULL,
    mime_type       VARCHAR(100) NOT NULL,
    status          content.kb_doc_status NOT NULL DEFAULT 'uploaded',
    error_message   TEXT,                         -- Описание ошибки при status='error'

    -- Опциональная привязка к оргструктуре или оборудованию
    department_id   UUID REFERENCES hr.departments(id),
    equipment_name  VARCHAR(300),                 -- Название оборудования/машины (свободный текст)

    -- Метаданные обработки
    text_extracted  BOOLEAN NOT NULL DEFAULT FALSE, -- Удалось ли извлечь текст
    ocr_applied     BOOLEAN NOT NULL DEFAULT FALSE, -- Применялся ли OCR
    chunks_count    INT NOT NULL DEFAULT 0,          -- Число чанков после индексации
    indexed_at      TIMESTAMPTZ,                     -- Когда документ стал indexed
    processed_at    TIMESTAMPTZ,                     -- Последняя попытка обработки

    uploaded_by     UUID NOT NULL,                -- auth.users.id
    uploaded_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_kb_file_size CHECK (file_size_bytes > 0 AND file_size_bytes <= 52428800) -- 50 MB max (п. 4.2.10)
);

CREATE INDEX idx_kb_docs_enterprise ON content.kb_documents(enterprise_id);
CREATE INDEX idx_kb_docs_category ON content.kb_documents(category);
CREATE INDEX idx_kb_docs_status ON content.kb_documents(status);
CREATE INDEX idx_kb_docs_department ON content.kb_documents(department_id) WHERE department_id IS NOT NULL;

CREATE TRIGGER trg_kb_docs_updated_at
    BEFORE UPDATE ON content.kb_documents
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE content.kb_documents IS 'Документы базы знаний предприятия. Источники для ИИ-генерации инструкций и тестов (п. 4.2.4).';
COMMENT ON COLUMN content.kb_documents.status IS 'uploaded → processing → indexed (доступен как источник) или error. Только indexed может быть выбран при генерации.';
COMMENT ON COLUMN content.kb_documents.text_extracted IS 'TRUE если текст успешно извлечён. FALSE = файл сохранён, но не может быть источником генерации.';
COMMENT ON COLUMN content.kb_documents.equipment_name IS 'Название оборудования/машины для привязки. Свободный текст, не справочник.';
COMMENT ON COLUMN content.kb_documents.chunks_count IS 'Число текстовых чанков после RAG-индексации. 0 = ещё не проиндексирован.';

-- ============================================================
-- Чанки текста для RAG (без pgvector)
-- ============================================================

CREATE TABLE content.kb_chunks (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    document_id     UUID NOT NULL REFERENCES content.kb_documents(id) ON DELETE CASCADE,
    chunk_index     INT NOT NULL,                 -- Порядковый номер чанка в документе
    text            TEXT NOT NULL,                -- Текст чанка
    source_page     INT,                          -- Номер страницы/раздела в исходном документе
    embedding_text  TEXT,                         -- Текстовое представление эмбеддинга (для внешней обработки)
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_kb_chunk_index UNIQUE (document_id, chunk_index)
);

CREATE INDEX idx_kb_chunks_document ON content.kb_chunks(document_id);

COMMENT ON TABLE content.kb_chunks IS 'Текстовые чанки документов базы знаний для RAG-поиска. Эмбеддинги хранятся как TEXT и обрабатываются вне БД.';
COMMENT ON COLUMN content.kb_chunks.embedding_text IS 'Текстовое представление вектора эмбеддинга. Формат зависит от внешнего сервиса индексации.';
COMMENT ON COLUMN content.kb_chunks.source_page IS 'Номер страницы или раздела в исходном документе для прослеживаемости ссылок в сгенерированном контенте.';