-- 000028_tariff_plans_seed.sql
-- enterprise: платные тарифные планы (п. 4.2.1 ТЗ, wireframe А.9)
-- и значение ENUM для аудита включения/отключения автопродления.
INSERT INTO enterprise.tariffs
    (id, name, max_employees, max_storage_mb, max_campaigns_per_month,
     max_ai_generations, period_months, price_rub, is_trial, is_active)
VALUES
    ('00000000-0000-0000-0000-000000000002', 'Базовый',  50,        20480,  30,  80,  1, 4900,  FALSE, TRUE),
    ('00000000-0000-0000-0000-000000000003', 'Стандарт', 250,       51200,  100, 200, 1, 9900,  FALSE, TRUE),
    ('00000000-0000-0000-0000-000000000004', 'Про',      2147483647,204800, 2147483647, 2147483647, 1, 19900, FALSE, TRUE)
ON CONFLICT (id) DO NOTHING;

ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'auto_renew_changed';
