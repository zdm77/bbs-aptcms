-- hr: Организационная структура (подразделения)
-- Пункты ТЗ: 4.2.2 (дерево, импорт, удаление/перемещение, документы подразделения)
-- ВНИМАНИЕ: Данная версия НЕ использует расширение ltree.
-- Материализованный путь хранится как TEXT в формате '/root_id/child_id/grandchild_id/'

-- ============================================================
-- Типы подразделений
-- ============================================================

CREATE TYPE hr.department_type AS ENUM (
    'workshop',     -- Цех
    'section',      -- Участок
    'brigade',      -- Бригада
    'department',   -- Отдел
    'sector'        -- Сектор
);

-- ============================================================
-- Подразделения
-- ============================================================

CREATE TABLE hr.departments (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    parent_id       UUID REFERENCES hr.departments(id),
    name            VARCHAR(300) NOT NULL,
    code            VARCHAR(50),                  -- Код подразделения для импорта/интеграций
    dept_type       hr.department_type NOT NULL,
    depth           SMALLINT NOT NULL DEFAULT 1,  -- 1 = верхний уровень, макс. 5
    materialized_path TEXT NOT NULL DEFAULT '/',   -- '/id1/id2/id3/' — путь от корня до себя включительно
    head_user_id    UUID,                         -- auth.users.id руководителя; назначение ТОЛЬКО через «Пользователи и роли»
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_department_name_parent UNIQUE (enterprise_id, parent_id, name),
    CONSTRAINT chk_department_depth CHECK (depth BETWEEN 1 AND 5)
);

-- Индексы
CREATE INDEX idx_departments_enterprise ON hr.departments(enterprise_id);
CREATE INDEX idx_departments_parent ON hr.departments(parent_id);
-- GIN-индекс по триграммам для быстрого поиска поддерева через LIKE '/id/%'
CREATE INDEX idx_departments_path_trgm ON hr.departments USING GIN(materialized_path gin_trgm_ops);
-- Обычный B-tree индекс для точных совпадений и сортировки
CREATE INDEX idx_departments_path_btree ON hr.departments(materialized_path);
CREATE INDEX idx_departments_head ON hr.departments(head_user_id) WHERE head_user_id IS NOT NULL;
CREATE INDEX idx_departments_code ON hr.departments(enterprise_id, code) WHERE code IS NOT NULL;

-- Триггер автообновления updated_at
CREATE TRIGGER trg_departments_updated_at
    BEFORE UPDATE ON hr.departments
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE hr.departments IS 'Иерархическое дерево подразделений предприятия. Макс. глубина 5 уровней (п. 4.2.2). Без расширения ltree.';
COMMENT ON COLUMN hr.departments.code IS 'Код подразделения для массового импорта и интеграций. Рекомендуется заполнять при выгрузке из внешних систем.';
COMMENT ON COLUMN hr.departments.depth IS 'Вычисляемая глубина в дереве. 1 = корневой элемент, макс. 5.';
COMMENT ON COLUMN hr.departments.materialized_path IS 'Материализованный путь в формате /id1/id2/id3/. Используется для запросов поддерева (WHERE materialized_path LIKE ''/root_id/%'') и проверки предков.';
COMMENT ON COLUMN hr.departments.head_user_id IS 'Руководитель подразделения. Назначается ТОЛЬКО через auth.users (роль department_head). Не редактируется из карточки подразделения.';

-- ============================================================
-- Функции для работы с материализованным путём
-- ============================================================

-- Вычисление materialized_path и depth при INSERT/UPDATE
CREATE OR REPLACE FUNCTION hr.compute_department_path()
RETURNS TRIGGER AS $$
DECLARE
    v_parent_path TEXT;
    v_parent_depth SMALLINT;
BEGIN
    IF NEW.parent_id IS NULL THEN
        NEW.materialized_path := '/' || NEW.id::TEXT || '/';
        NEW.depth := 1;
    ELSE
        SELECT materialized_path, depth INTO v_parent_path, v_parent_depth
        FROM hr.departments WHERE id = NEW.parent_id;

        IF NOT FOUND THEN
            RAISE EXCEPTION 'Parent department % not found', NEW.parent_id;
        END IF;

        NEW.materialized_path := v_parent_path || NEW.id::TEXT || '/';
        NEW.depth := v_parent_depth + 1;
    END IF;

    IF NEW.depth > 5 THEN
        RAISE EXCEPTION 'Department hierarchy depth exceeds maximum of 5 levels (got %)', NEW.depth;
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_compute_department_path
    BEFORE INSERT OR UPDATE OF parent_id ON hr.departments
    FOR EACH ROW EXECUTE FUNCTION hr.compute_department_path();

-- Обновление путей всех потомков при перемещении подразделения
CREATE OR REPLACE FUNCTION hr.update_children_paths()
RETURNS TRIGGER AS $$
BEGIN
    -- Срабатывает только если materialized_path изменился (т.е. произошло перемещение)
    IF OLD.materialized_path IS DISTINCT FROM NEW.materialized_path THEN
        UPDATE hr.departments
        SET materialized_path = NEW.materialized_path || SUBSTRING(materialized_path FROM LENGTH(OLD.materialized_path) + 1),
            depth = NEW.depth + (depth - OLD.depth)
        WHERE materialized_path LIKE OLD.materialized_path || '%'
          AND id != NEW.id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_update_children_paths
    AFTER UPDATE OF materialized_path ON hr.departments
    FOR EACH ROW EXECUTE FUNCTION hr.update_children_paths();

COMMENT ON FUNCTION hr.compute_department_path() IS 'Автоматически вычисляет materialized_path и depth при создании или перемещении подразделения. Проверяет лимит глубины 5.';
COMMENT ON FUNCTION hr.update_children_paths() IS 'Каскадно обновляет materialized_path и depth всех потомков при перемещении родительского подразделения.';

-- ============================================================
-- Документы подразделения
-- ============================================================

CREATE TABLE hr.department_documents (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    department_id   UUID NOT NULL REFERENCES hr.departments(id) ON DELETE CASCADE,
    file_url        TEXT NOT NULL,
    file_name       VARCHAR(500) NOT NULL,
    file_size_bytes BIGINT NOT NULL,
    mime_type       VARCHAR(100) NOT NULL,
    description     TEXT,
    uploaded_by     UUID NOT NULL,                -- auth.users.id
    uploaded_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_dept_docs_department ON hr.department_documents(department_id);

COMMENT ON TABLE hr.department_documents IS 'Документы, прикреплённые к подразделению: распорядок, схемы эвакуации и пр. (п. 4.2.2).';

-- ============================================================
-- Журнал операций над оргструктурой
-- ============================================================

CREATE TABLE hr.department_operations_log (
    id              BIGSERIAL PRIMARY KEY,
    enterprise_id   UUID NOT NULL,
    department_id   UUID NOT NULL,
    operation       VARCHAR(20) NOT NULL,          -- 'created', 'updated', 'moved', 'deleted'
    actor_user_id   UUID NOT NULL,
    source_parent_id UUID,
    target_parent_id UUID,
    details         JSONB,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_dept_ops_enterprise ON hr.department_operations_log(enterprise_id, created_at DESC);
CREATE INDEX idx_dept_ops_department ON hr.department_operations_log(department_id, created_at DESC);

COMMENT ON TABLE hr.department_operations_log IS 'Журнал операций над оргструктурой. Дублирует записи в auth.audit_log для быстрого доступа из UI оргструктуры.';