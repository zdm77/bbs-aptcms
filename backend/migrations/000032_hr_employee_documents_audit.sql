-- Дополнительное значение auth.audit_action_type для прикрепления документа сотрудника (п. 4.2.3).
-- Одно значение на файл: следующий ALTER TYPE ... ADD VALUE в той же неявной
-- транзакции падает (многооператорный Exec выполняется в неявной транзакции).
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'employee_document_added';
