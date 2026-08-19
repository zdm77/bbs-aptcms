// Package notification реализует модуль уведомлений (п. 4.2.9):
// центр уведомлений кадровика, триггеры, быстрые действия и каналы доставки.
// Схема данных — analytics.* (миграция 000017, расширение 000034).
package notification

import (
	"errors"
	"time"
)

// Типы уведомлений (значения ENUM analytics.notification_type, 000017).
const (
	TypeEscalation         = "escalation"
	TypeAppealSubmitted    = "appeal_submitted"
	TypeAppealDeadlineSoon = "appeal_deadline_soon"
	TypeOpenAnswerReview   = "open_answer_review"
	TypeEmployeeFailedTest = "employee_failed_test"
	TypeEmployeeMissedLine = "employee_missed_deadline"
	TypeCampaignCompleted  = "campaign_completed"
	TypeNoteReminder       = "note_reminder"
	TypeExportReady        = "export_ready"
	TypeExportDeleted      = "export_deleted"
	TypeAssignmentNew      = "assignment_new"
	TypeAssignmentReminder = "assignment_reminder"
	TypeAssignmentOverdue  = "assignment_overdue"
	TypeAppealResolved     = "appeal_resolved"
)

// Целевые роли уведомления (значения ENUM analytics.notification_target, 000017).
const (
	TargetHRSpecialist    = "hr_specialist"
	TargetEnterpriseAdmin = "enterprise_admin"
	TargetDepartmentHead  = "department_head"
	TargetEmployee        = "employee"
)

// Связанные сущности (значения related_entity_type).
const (
	EntityNote = "note"
)

// Группы центра уведомлений (ТЗ 4.2.9: эскалации / апелляции / напоминания / прочие).
const (
	GroupEscalations = "escalations"
	GroupAppeals     = "appeals"
	GroupReminders   = "reminders"
	GroupOther       = "other"
)

// Быстрые действия из карточки уведомления (п. 4.2.9).
const (
	ActionOpenNote       = "open_note"       // Перейти к заметке
	ActionSnoozeReminder = "snooze_reminder" // Отложить напоминание
)

// Действия журнала операций (значения auth.audit_action_type, добавлены 000034).
const (
	AuditNoteNotified        = "note_notified"
	AuditNoteReminderSnoozed = "note_reminder_snoozed"
	AuditNotificationReadAll = "notification_read_all"
)

// Срок хранения уведомлений — 90 дней с момента создания (п. 4.2.9).
const NotificationRetention = 90 * 24 * time.Hour

// Ошибки домена.
var (
	ErrNotificationNotFound          = errors.New("уведомление не найдено")
	ErrNotificationForbidden         = errors.New("нет прав на это уведомление")
	ErrNotificationActionUnsupported = errors.New("действие не поддерживается для этого типа уведомления")
	ErrInvalidSnoozeTime             = errors.New("неверное время отложенного напоминания")
)

// QuickAction — быстрое действие из карточки уведомления (JSONB quick_actions).
type QuickAction struct {
	Action string         `json:"action"`
	Label  string         `json:"label"`
	Params map[string]any `json:"params,omitempty"`
}

// Notification — строка analytics.notifications.
type Notification struct {
	ID                string        `json:"id"`
	EnterpriseID      string        `json:"enterprise_id"`
	TargetRole        string        `json:"target_role"`
	TargetUserID      *string       `json:"target_user_id,omitempty"`
	Type              string        `json:"type"`
	Title             string        `json:"title"`
	Body              string        `json:"body"`
	IsRead            bool          `json:"is_read"`
	RelatedEntityType *string       `json:"related_entity_type,omitempty"`
	RelatedEntityID   *string       `json:"related_entity_id,omitempty"`
	DepartmentID      *string       `json:"department_id,omitempty"`
	RemindAt          *time.Time    `json:"remind_at,omitempty"`
	QuickActions      []QuickAction `json:"quick_actions"`
	CreatedAt         time.Time     `json:"created_at"`
	ReadAt            *time.Time    `json:"read_at,omitempty"`
	ExpiresAt         time.Time     `json:"expires_at"`
}

// NotificationFilter — параметры фильтрации центра уведомлений.
type NotificationFilter struct {
	Type         string
	IsRead       *bool
	Search       string
	DepartmentID string
	CampaignID   string
	From         *time.Time
	To           *time.Time
	Since        *time.Time // created_at > since (для опроса «новых», RFC3339)
	Page         int
	Limit        int
}

// NotificationList — страница центра уведомлений.
type NotificationList struct {
	Items       []Notification `json:"items"`
	Total       int            `json:"total"`
	Page        int            `json:"page"`
	Limit       int            `json:"limit"`
	UnreadCount int            `json:"unreadCount"`
}

// UnreadStats — счётчики непрочитанных для карточек центра (по группам).
type UnreadStats struct {
	Total       int `json:"total"`
	Escalations int `json:"escalations"`
	Appeals     int `json:"appeals"`
	Reminders   int `json:"reminders"`
	Other       int `json:"other"`
}

// GroupOf тип возвращает группу центра уведомлений для типа (Эскалации/Апелляции/Напоминания/Прочие).
func GroupOf(t string) string {
	switch t {
	case TypeNoteReminder:
		return GroupReminders
	case TypeEscalation, TypeEmployeeFailedTest, TypeEmployeeMissedLine, TypeCampaignCompleted:
		return GroupEscalations
	case TypeAppealSubmitted, TypeAppealDeadlineSoon, TypeAppealResolved, TypeOpenAnswerReview:
		return GroupAppeals
	default:
		return GroupOther
	}
}

// DueNote — созревшее напоминание из hr.notes для worker'а.
type DueNote struct {
	ID           string
	EnterpriseID string
	AuthorUserID *string
	AuthorEmail  string // реальный адрес автора из auth.users (может быть пустым)
	DepartmentID *string
	Text         string
}
