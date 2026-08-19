-- 000018_default_tariffs.sql
-- enterprise: начальные данные для тарифных планов

INSERT INTO enterprise.tariffs (id, name, max_employees, max_storage_mb, max_campaigns_per_month, max_ai_generations, period_months, price_rub, is_trial, is_active)
VALUES (
    '00000000-0000-0000-0000-000000000001',
    'Пробный',
    10,
    1024,
    10,
    0,
    1,
    0,
    TRUE,
    TRUE
)
ON CONFLICT (id) DO NOTHING;
