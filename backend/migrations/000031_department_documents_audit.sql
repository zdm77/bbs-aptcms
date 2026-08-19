-- Значения auth.audit_action_type для документов подразделения (п. 4.2.2).
--
-- Загрузка и удаление прикреплённых к подразделению документов фиксируется
-- в журнале операций (п. 4.2.14). Обработчики в internal/hr пишут в
-- auth.audit_log действия 'department_document_added' / 'department_document_removed'.
--
-- Файл выполняется одним Exec без явной транзакции, поэтому
-- ALTER TYPE ... ADD VALUE допустим (PostgreSQL >= 12).

ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'department_document_added';
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'department_document_removed';

COMMENT ON TYPE auth.audit_action_type IS
    'Справочник журналируемых операций (п. 4.2.14). Добавлены значения для загрузки/удаления документов подразделения (п. 4.2.2).';