-- 000039_email_confirmation.sql
-- Классический вход по email+пароль: подтверждение email по ссылке и сброс пароля.
-- ТЗ: doc/ТЗ/instruction классического входа (email+пароль, подтверждение ссылкой).

-- 1. Подтверждение email. DEFAULT TRUE: существующие пользователи (включая dev)
--    остаются подтверждёнными, жёстко dev-режим не блокируем. Новые саморсгистрации
--    создают аккаунт с email_confirmed = FALSE и шлют письмо со ссылкой.
ALTER TABLE auth.users ADD COLUMN email_confirmed BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE auth.users ADD COLUMN email_verified_at TIMESTAMPTZ NULL;

-- 2. Токены подтверждения и сброса пароля (SHA-256, сам токен не хранится).
CREATE TYPE auth.email_token_purpose AS ENUM ('email_confirmation','password_reset');

CREATE TABLE auth.email_tokens (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id    UUID NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
    token_hash VARCHAR(64) NOT NULL,
    purpose    auth.email_token_purpose NOT NULL,
    used       BOOLEAN NOT NULL DEFAULT FALSE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_email_token_expiry CHECK (expires_at > created_at)
);

CREATE INDEX idx_email_token_active ON auth.email_tokens(user_id, purpose) WHERE used = FALSE;
CREATE INDEX idx_email_token_expiry ON auth.email_tokens(expires_at) WHERE used = FALSE;

-- 3. Новые действия журнала операций.
-- ВНИМАНИЕ: новые значения enum НЕЛЬЗЯ использовать в этой же транзакции.
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'email_confirmed';
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'password_reset';