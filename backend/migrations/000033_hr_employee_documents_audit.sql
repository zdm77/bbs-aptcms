-- Дополнительное значение auth.audit_action_type для удаления документа сотрудника (п. 4.2.3).
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'employee_document_removed';
