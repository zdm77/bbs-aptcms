-- platform: настройки хранилища
-- Пункты ТЗ: 4.2.1 (хранилище), 4.2.11 (тарифы и лимиты)

-- Добавляем настройку корня хранилища файлов
INSERT INTO platform.settings (
    key, 
    value, 
    category, 
    label, 
    description, 
    value_type, 
    is_secret, 
    sort_order
) VALUES (
    'storage.root',
    NULL,
    'storage',
    'Корень хранилища файлов',
    'Абсолютный путь к каталогу на сервере, в котором будут храниться файлы предприятий. Если не задан, используется ~/BBS-APTCMS/storage. Смена пути при наличии файлов будет запрещена (ограничение появится вместе с модулем хранения).',
    'string',
    FALSE,
    10
)
ON CONFLICT (key) DO NOTHING;