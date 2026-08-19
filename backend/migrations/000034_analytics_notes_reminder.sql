-- Уведомления: поддержка напоминаний из заметок (п. 4.2.9, 4.2.3.1)
-- 1) Единый фильтр «по подразделению» в центре уведомлений — денормализованная колонка.
-- 2) Идемпотентность срабатывания напоминания (одно уведомление на заметку).
-- 3) Новые действия журнала операций для уведомлений.
--
-- ВАЖНО: ALTER TYPE ... ADD VALUE требует неявной транзакции (PostgreSQL >= 12),
-- поэтому новые значения ENUM в этом же файле НЕ используются.

-- ============================================================
-- 1. department_id в center уведомлений
-- ============================================================

ALTER TABLE analytics.notifications
    ADD COLUMN IF NOT EXISTS department_id UUID REFERENCES hr.departments(id);

CREATE INDEX IF NOT EXISTS idx_notifications_department
    ON analytics.notifications(department_id)
    WHERE department_id IS NOT NULL;

COMMENT ON COLUMN analytics.notifications.department_id IS
    'Подразделение для фильтрации центра уведомлений (денормализовано из источника: для заметки — из hr.notes.department_id).';

-- ============================================================
-- 2. Идемпотентность напоминания из заметки
-- ============================================================

-- Гарантирует одно уведомление note_reminder на заметку, даже под
-- конкурентными тиками worker'а. Worker использует INSERT ... ON CONFLICT DO NOTHING.
CREATE UNIQUE INDEX IF NOT EXISTS uq_notification_note_reminder
    ON analytics.notifications(related_entity_id)
    WHERE notification_type = 'note_reminder' AND related_entity_type = 'note';

-- ============================================================
-- 3. Действия журнала операций для уведомлений
-- ============================================================

ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'note_notified';
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'note_reminder_snoozed';
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'notification_read_all';