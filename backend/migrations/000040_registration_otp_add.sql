-- 000040_registration_otp_add.sql
-- Регистрационный код подтверждения (OTP по email, до создания аккаунта).
-- Одноразовый код подтверждает парольную регистрацию (кнопка «Выслать»).

-- Ключ для регистрационного кода: аккаунта ещё нет, поэтому привязываемся к email.
ALTER TABLE auth.otp_codes ADD COLUMN email VARCHAR(255) NULL;

-- Назначение регистрационного кода.
-- ВНИМАНИЕ: новый элемент enum НЕЛЬЗЯ ссылаться в этой же транзакции
-- (SQLSTATE 55P04) — CHECK chk_otp_channel правится отдельной миграцией 000041.
ALTER TYPE auth.otp_purpose ADD VALUE IF NOT EXISTS 'registration';

-- Быстрый поиск активного регистрационного кода по email.
CREATE INDEX idx_otp_email_active ON auth.otp_codes(email, purpose) WHERE used = FALSE;