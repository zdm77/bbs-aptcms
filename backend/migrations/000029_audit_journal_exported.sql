-- Добавление значения auth.audit_action_type для выгрузки журнала операций.
--
-- П. 4.2.14 ТЗ: «Сам факт выгрузки журнала фиксируется в журнале отдельной
-- записью». POST /api/audit/logs/export пишет в auth.audit_log действие
-- 'journal_exported' (см. logJournalExport в internal/api/router.go).
--
-- Файл выполняется одним Exec без явной транзакции, поэтому
-- ALTER TYPE ... ADD VALUE допустим (PostgreSQL >= 12). Значение не
-- используется в этом же файле.

ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'journal_exported';

COMMENT ON TYPE auth.audit_action_type IS
    'Справочник журналируемых операций (п. 4.2.14). journal_exported — выгрузка самого журнала.';