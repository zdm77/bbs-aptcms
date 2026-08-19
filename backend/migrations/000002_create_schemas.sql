-- Создание схем и необходимых расширений
-- Idempotent: безопасно выполнять повторно

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pg_trgm";      -- Для поиска по ФИО, тексту вопросов


CREATE SCHEMA IF NOT EXISTS auth;
CREATE SCHEMA IF NOT EXISTS enterprise;
CREATE SCHEMA IF NOT EXISTS hr;
CREATE SCHEMA IF NOT EXISTS content;
CREATE SCHEMA IF NOT EXISTS campaigns;
CREATE SCHEMA IF NOT EXISTS analytics;

-- Комментарии для документации
COMMENT ON SCHEMA auth IS 'Аутентификация, роли, 2FA, аудит (п. 4.6 ТЗ)';
COMMENT ON SCHEMA enterprise IS 'Профиль предприятия, тарифы, биллинг (п. 4.2.1, 4.2.11 ТЗ)';
COMMENT ON SCHEMA hr IS 'Оргструктура, сотрудники, заметки. Содержит ПДн (п. 4.2.2, 4.2.3, 4.2.13 ТЗ)';
COMMENT ON SCHEMA content IS 'База знаний, инструкции, тесты, RAG-индексы (п. 4.2.4, 4.2.5, 4.4 ТЗ)';
COMMENT ON SCHEMA campaigns IS 'Рассылки, назначения, попытки, подтверждения (п. 4.2.6, 4.2.7 ТЗ)';
COMMENT ON SCHEMA analytics IS 'Апелляции, эскалации, уведомления, экспорт (п. 4.2.8, 4.2.9 ТЗ)';