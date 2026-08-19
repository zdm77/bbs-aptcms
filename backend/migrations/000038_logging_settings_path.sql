-- platform: настройка пути к журналу сервера
-- Журнал (internal/logging) пишется в файл с дневной ротацией; путь задаётся
-- в админке («Сервер» → «Сервер web»), применяется без перезапуска сервера.
-- Пустое значение означает каталог по умолчанию (~/BBS-APTCMS/log).

INSERT INTO platform.settings
    (key, value, category, label, description, value_type, is_secret, sort_order)
VALUES
    ('logging.path', NULL, 'logging',
     'Путь к журналу сервера',
     'Каталог файлов журнала. Пустое значение — по умолчанию (~/BBS-APTCMS/log). Файлы создаются по дням (server-YYYY-MM-DD.log) и хранятся 7 дней.',
     'string', FALSE, 20)
ON CONFLICT (key) DO NOTHING;