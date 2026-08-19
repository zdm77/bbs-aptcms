-- 000035_login_code_sandbox.sql
-- Вход по коду на email + ознакомительная песочница.
-- ТЗ: `doc/ТЗ/instruction/00_Изменение_системы_входа.md` (пп. 4.2.1, 4.6, 4.2.12, 4.2.13).

-- 1. Новый статус пользователя `draft` — «Попробовать»: пользователь без своего
--    предприятия, привязан к единому системному sandbox-тенанту.
ALTER TYPE auth.user_status ADD VALUE IF NOT EXISTS 'draft';

-- 2. `password_hash` становится nullable: аккаунт, вошедший по коду на email,
--    пароля не имеет (может установить его позже в настройках).
ALTER TABLE auth.users ALTER COLUMN password_hash DROP NOT NULL;

-- 3. Назначение ОТП для входа по коду на email (6 цифр, 5 мин, канал email).
-- ВНИМАНИЕ: новый элемент enum НЕЛЬЗЯ использовать в этой же транзакции
-- (SQLSTATE 55P04). Ограничение канала расширяется отдельной миграцией 000036.
ALTER TYPE auth.otp_purpose ADD VALUE IF NOT EXISTS 'email_login';

-- 3.1 Новые действия журнала операций для песочницы.
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'draft_created';
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'draft_registered';

-- 5. Черновик пользователя (JSONB-сторедж песочницы).
--    Хранит срез оргструктуры, карточек сотрудников, инструкций, тестов и
--    ссылок на загруженные файлы. При привязке материализуется в реальное
--    предприятие и удаляется.
CREATE TABLE IF NOT EXISTS auth.user_draft_workspace (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id             UUID NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
    data                JSONB NOT NULL DEFAULT '{}',
    ai_generations_used INT NOT NULL DEFAULT 0,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_draft_workspace_user UNIQUE (user_id)
);

CREATE TRIGGER trg_draft_workspace_updated_at
    BEFORE UPDATE ON auth.user_draft_workspace
    FOR EACH ROW EXECUTE FUNCTION auth.update_updated_at();

CREATE INDEX idx_draft_workspace_user ON auth.user_draft_workspace(user_id);

-- 6. Единый системный sandbox-тенант (одна предсозданная платформенная запись,
--    НЕ на каждого пользователя — «записей не плодим»). К нему привязываются
--    все draft-пользователи, поэтому `enterprise_id` остаётся NOT NULL и
--    скоупинг/JWT не ломаются. ИНН '0000000000': проходит regex-проверку БД,
--    но не проходит проверку контрольной суммы в приложении, поэтому такой
--    ИНН нельзя зарегистрировать как реальное предприятие.
INSERT INTO enterprise.enterprises (id, name, inn, timezone, language, registration_date, auto_renew)
SELECT '00000000-0000-0000-0000-000000000001', 'Демо (Попробовать)', '0000000000',
       'Europe/Moscow', 'ru', NOW(), FALSE
WHERE NOT EXISTS (
    SELECT 1 FROM enterprise.enterprises WHERE id = '00000000-0000-0000-0000-000000000001'
);