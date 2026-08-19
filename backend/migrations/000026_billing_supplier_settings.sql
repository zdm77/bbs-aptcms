-- platform: настройки поставщика для формирования счётов

-- Добавляем настройки поставщика для автосчёта
INSERT INTO platform.settings (
    key, 
    value, 
    category, 
    label, 
    description, 
    value_type, 
    is_secret, 
    sort_order
) VALUES 
('billing.supplier.name', NULL, 'billing', 'Поставщик: наименование', 'Наименование юридического лица, выставляющего счёт', 'string', FALSE, 10),
('billing.supplier.inn', NULL, 'billing', 'Поставщик: ИНН', 'ИНН поставщика (для счётов)', 'string', FALSE, 20),
('billing.supplier.kpp', NULL, 'billing', 'Поставщик: КПП', 'КПП поставщика (для счётов)', 'string', FALSE, 30),
('billing.supplier.bank_name', NULL, 'billing', 'Поставщик: банк', 'Наименование банка поставщика', 'string', FALSE, 40),
('billing.supplier.bik', NULL, 'billing', 'Поставщик: БИК', 'БИК банка поставщика', 'string', FALSE, 50),
('billing.supplier.account', NULL, 'billing', 'Поставщик: расчётный счёт', 'Номер расчётного счёта поставщика', 'string', FALSE, 60),
('billing.supplier.corr_account', NULL, 'billing', 'Поставщик: корр. счёт', 'Номер корреспондентского счёта банка', 'string', FALSE, 70),
('billing.supplier.vat', 'Без НДС', 'billing', 'Поставщик: НДС', 'Текстовая строка по НДС (например, "Без НДС", "НДС 20%", и т.п.)', 'string', FALSE, 80)
ON CONFLICT (key) DO NOTHING;

-- Добавляем константу для новой категории в settings
-- (в Go-коде добавим константу KEY_BILLING_SUPPLIER_NAME и т.д.)