-- 000041_registration_otp_channel.sql
-- Расширяем CHECK chk_otp_channel для назначения 'registration' (канал email).
-- Отдельная миграция: новый enum-элемент нельзя использовать в транзакции,
-- где он создан (SQLSTATE 55P04), поэтому констрейнт правим следом за 000040.
ALTER TABLE auth.otp_codes DROP CONSTRAINT chk_otp_channel;
ALTER TABLE auth.otp_codes ADD CONSTRAINT chk_otp_channel CHECK (
    (purpose = 'two_fa' AND channel IN ('sms', 'email')) OR
    (purpose = 'employee_login' AND channel = 'sms') OR
    (purpose = 'terminal_access' AND channel = 'terminal') OR
    (purpose = 'registration' AND channel = 'email')
);