-- enterprise: Банковские реквизиты и реестр финансовых документов
-- Пункты ТЗ: 4.2.1 (реквизиты), 4.2.11 (биллинг, реестр документов)

-- ============================================================
-- Банковские реквизиты
-- ============================================================

CREATE TABLE enterprise.bank_details (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id       UUID NOT NULL REFERENCES enterprise.enterprises(id),
    bank_name           VARCHAR(500) NOT NULL,
    bik                 CHAR(9) NOT NULL,
    correspondent_account CHAR(20) NOT NULL,
    checking_account    CHAR(20) NOT NULL,
    recipient_name      VARCHAR(500) NOT NULL,
    recipient_inn       VARCHAR(12) NOT NULL,
    recipient_kpp       VARCHAR(9),
    is_current          BOOLEAN NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_bik_format CHECK (bik ~ '^\d{9}$'),
    CONSTRAINT chk_account_format CHECK (checking_account ~ '^\d{20}$' AND correspondent_account ~ '^\d{20}$')
);

CREATE INDEX idx_bank_details_enterprise ON enterprise.bank_details(enterprise_id);
CREATE UNIQUE INDEX idx_bank_details_current ON enterprise.bank_details(enterprise_id) WHERE is_current = TRUE;

CREATE TRIGGER trg_bank_details_updated_at
    BEFORE UPDATE ON enterprise.bank_details
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE enterprise.bank_details IS 'Банковские реквизиты предприятия. Только одна запись is_current=TRUE (п. 4.2.1).';

-- ============================================================
-- История изменений реквизитов
-- ============================================================

CREATE TABLE enterprise.bank_details_history (
    id                  BIGSERIAL PRIMARY KEY,
    bank_details_id     UUID NOT NULL REFERENCES enterprise.bank_details(id),
    changed_by          UUID NOT NULL,          -- auth.users.id
    field_name          VARCHAR(50) NOT NULL,
    old_value           TEXT,
    new_value           TEXT,
    changed_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_bank_history_details ON enterprise.bank_details_history(bank_details_id, changed_at DESC);

COMMENT ON TABLE enterprise.bank_details_history IS 'История изменений банковских реквизитов (п. 4.2.1, 4.2.13).';

-- ============================================================
-- Реестр финансовых документов
-- ============================================================

CREATE TYPE enterprise.doc_type AS ENUM (
    'invoice',          -- Счёт
    'upd',              -- УПД
    'contract',         -- Договор
    'supplement',       -- Доп. соглашение
    'act'               -- Акт
);

CREATE TYPE enterprise.payment_status AS ENUM (
    'unpaid',
    'partially_paid',
    'paid'
);

CREATE TABLE enterprise.billing_documents (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    doc_type        enterprise.doc_type NOT NULL,
    doc_number      VARCHAR(50) NOT NULL,
    issued_at       DATE NOT NULL,
    amount_rub      NUMERIC(12,2) NOT NULL,
    payment_status  enterprise.payment_status NOT NULL DEFAULT 'unpaid',
    paid_at         DATE,
    file_url        TEXT,                       -- Путь к PDF в хранилище
    comment         TEXT,
    parent_doc_id   UUID REFERENCES enterprise.billing_documents(id), -- связь счёт↔УПД↔акт
    is_auto_generated BOOLEAN NOT NULL DEFAULT FALSE,
    created_by      UUID,                       -- auth.users.id (NULL для автогенерации)
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_amount_positive CHECK (amount_rub >= 0),
    CONSTRAINT chk_paid_date CHECK (paid_at >= issued_at)
);

CREATE INDEX idx_billing_docs_enterprise ON enterprise.billing_documents(enterprise_id, issued_at DESC);
CREATE INDEX idx_billing_docs_parent ON enterprise.billing_documents(parent_doc_id) WHERE parent_doc_id IS NOT NULL;

CREATE TRIGGER trg_billing_docs_updated_at
    BEFORE UPDATE ON enterprise.billing_documents
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

COMMENT ON TABLE enterprise.billing_documents IS 'Реестр финансовых документов (п. 4.2.11). Автогенерированные документы не удаляются.';
COMMENT ON COLUMN enterprise.billing_documents.parent_doc_id IS 'Связь: счёт→УПД→акт, договор→доп.соглашение (п. 4.2.11).';