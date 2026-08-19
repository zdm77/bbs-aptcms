-- enterprise: расширение таблицы billing_documents для функционала ТЗ 4.2.11

-- Добавляем колонки, необходимые для хранения файлов
ALTER TABLE enterprise.billing_documents 
ADD COLUMN file_name VARCHAR(500),
ADD COLUMN file_size_bytes BIGINT,
ADD COLUMN subscription_period_ends DATE;

-- Добавляем CHECK-ограничение для file_size_bytes
ALTER TABLE enterprise.billing_documents 
ADD CONSTRAINT chk_file_size_bytes CHECK (file_size_bytes IS NULL OR file_size_bytes > 0);

-- Уникальный частичный индекс для идемпотентности автосчёта
CREATE UNIQUE INDEX idx_billing_docs_auto_invoice_uniq 
ON enterprise.billing_documents(enterprise_id, subscription_period_ends) 
WHERE doc_type = 'invoice' AND is_auto_generated = TRUE;

-- Таблица истории изменений документов
CREATE TABLE enterprise.billing_documents_history (
    id              BIGSERIAL PRIMARY KEY,
    document_id     UUID NOT NULL REFERENCES enterprise.billing_documents(id) ON DELETE CASCADE,
    changed_by      UUID,                       -- auth.users.id (NULL для системных)
    action          VARCHAR(30) NOT NULL,      -- 'created', 'file_uploaded', 'file_replaced', 
                                               -- 'status_changed', 'comment_changed', 'linked', 'unlinked'
    field_name      VARCHAR(50),               -- для конкретного изменённого поля
    old_value       TEXT,                      -- предыдущее значение
    new_value       TEXT,                      -- новое значение
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_billing_docs_hist_document ON enterprise.billing_documents_history(document_id, created_at DESC);

COMMENT ON TABLE enterprise.billing_documents_history IS 'История изменений финансовых документов (п. 4.2.11).';

-- Добавляем новое значение в перечисление типов аудита
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'billing_doc_deleted';