-- Дополнительные значения auth.audit_action_type для биллинг-документов.
--
-- Сервис создания финансового документа (enterprise.CreateBillingDocument) пишет
-- в auth.audit_log действие 'billing_document_created'. Этого значения не было
-- в ENUM auth.audit_action_type, из-за чего INSERT в auth.audit_log падал,
-- транзакция создания документа оказывалась в состоянии отката, а commit
-- завершался ошибкой «commit unexpectedly resulted in rollback».
--
-- ВАЖНО: ALTER TYPE ... ADD VALUE нельзя выполнять внутри одной транзакции
-- с другими операторами (PostgreSQL, P0002), поэтому файл изолирован.

ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'billing_document_created';