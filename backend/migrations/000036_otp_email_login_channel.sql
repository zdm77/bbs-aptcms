-- 000036_otp_email_login_channel.sql
-- Отдельная миграция: расширить ограничение канала OTP под назначение
-- 'email_login' (только email). Вынесено из 000035, т.к. новый элемент enum
-- нельзя использовать в той же транзакции, где он добавлен (SQLSTATE 55P04).

ALTER TABLE auth.otp_codes DROP CONSTRAINT IF EXISTS chk_otp_channel;
ALTER TABLE auth.otp_codes ADD CONSTRAINT chk_otp_channel CHECK (
    (purpose = 'two_fa' AND channel IN ('sms','email')) OR
    (purpose = 'employee_login' AND channel = 'sms') OR
    (purpose = 'terminal_access' AND channel = 'terminal') OR
    (purpose = 'email_login' AND channel = 'email')
);