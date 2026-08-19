-- platform: настройка уровня журналирования сервера
-- Пункт ТЗ: журналирование сервера; уровень берётся из настроек админки
-- и применяется без перезапуска (internal/logging).

INSERT INTO platform.settings
    (key, value, category, label, description, value_type, is_secret, sort_order)
VALUES
    ('logging.level', 'error', 'logging',
     'Уровень журналирования',
     'Какие записи писать в журнал сервера: чем выше уровень, тем меньше записей. По умолчанию — только ошибки. Применяется без перезапуска сервера.',
     'select', FALSE, 10)
ON CONFLICT (key) DO NOTHING;