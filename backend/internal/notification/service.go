package notification

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"bbs-aptcms/backend/internal/audit"
)

// ActorContext — сведения о вызывающем для журнала операций.
type ActorContext struct {
	UserID    string
	Role      string
	ClientIP  string
	UserAgent string
}

// Service оркестрирует модуль уведомлений (центр, действия).
type Service struct {
	repo  *Repository
	email EmailSender
}

// NewService создаёт Service.
func NewService(repo *Repository) *Service {
	return &Service{repo: repo, email: StubEmailSender{}}
}

// SetEmailSender заменяет канал доставки email (по умолчанию заглушка).
func (s *Service) SetEmailSender(e EmailSender) {
	if e != nil {
		s.email = e
	}
}

// List возвращает страницу центра уведомлений.
func (s *Service) List(ctx context.Context, enterpriseID, userID, role string, f NotificationFilter) (*NotificationList, error) {
	return s.repo.List(ctx, enterpriseID, userID, role, f)
}

// UnreadStats возвращает счётчики непрочитанных по группам.
func (s *Service) UnreadStats(ctx context.Context, enterpriseID, userID, role string) (*UnreadStats, error) {
	return s.repo.UnreadStats(ctx, enterpriseID, userID, role)
}

// MarkRead помечает одно уведомление прочитанным.
func (s *Service) MarkRead(ctx context.Context, enterpriseID, id, userID string) error {
	err := s.repo.MarkRead(ctx, enterpriseID, id, userID)
	if err == sql.ErrNoRows {
		return ErrNotificationNotFound
	}
	return err
}

// MarkAllRead помечает все видимые уведомления прочитанным и фиксирует в журнале.
func (s *Service) MarkAllRead(ctx context.Context, enterpriseID, userID, role string, actor ActorContext) error {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("mark-all-read begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.repo.MarkAllRead(ctx, tx, enterpriseID, userID, role); err != nil {
		return err
	}
	if err := s.logAudit(ctx, tx, enterpriseID, actor, AuditNotificationReadAll, "notification", "", nil); err != nil {
		return err
	}
	return tx.Commit()
}

// ApplyAction выполняет быстрое действие из карточки уведомления (п. 4.2.9).
func (s *Service) ApplyAction(ctx context.Context, enterpriseID, id string, actor ActorContext, action string, params map[string]any) (map[string]any, error) {
	n, err := s.repo.Get(ctx, enterpriseID, id)
	if err != nil {
		return nil, err
	}
	if n == nil {
		return nil, ErrNotificationNotFound
	}
	// Доступ: уведомление адресовано текущему пользователю или роли, к которой он принадлежит.
	if !visibleTo(n, actor) {
		return nil, ErrNotificationForbidden
	}

	switch action {
	case ActionOpenNote:
		// Навигация выполняется на клиенте; возвращаем целевой объект.
		target := ""
		if n.RelatedEntityType != nil && *n.RelatedEntityType == EntityNote && n.RelatedEntityID != nil {
			target = "/sketch/notes"
		}
		return map[string]any{"ok": true, "target": target}, nil

	case ActionSnoozeReminder:
		return s.snoozeReminder(ctx, enterpriseID, n, actor, params)

	default:
		return nil, ErrNotificationActionUnsupported
	}
}

// snoozeReminder откладывает напоминание: сдвигает remind_at заметки и помечает
// уведомление прочитанным. Запись в журнал операций — best-effort: сбой журнала
// (например, отсутствие enum из-за неприменённой миграции) не откатывает перенос
// срока пользовательского напоминания.
func (s *Service) snoozeReminder(ctx context.Context, enterpriseID string, n *Notification, actor ActorContext, params map[string]any) (map[string]any, error) {
	if n.RelatedEntityID == nil {
		return nil, ErrNotificationActionUnsupported
	}
	raw, _ := params["remind_at"].(string)
	if raw == "" {
		return nil, ErrInvalidSnoozeTime
	}
	remindAt, err := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	if err != nil || !remindAt.After(time.Now()) {
		return nil, ErrInvalidSnoozeTime
	}

	// Основная мутация: перенос напоминания + отметка уведомления прочитанным.
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("snooze begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := s.repo.SnoozeNoteReminder(ctx, tx, *n.RelatedEntityID, remindAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotificationNotFound
		}
		return nil, err
	}
	// Убираем старое напоминание из центра: при откладывании снимаем запись
	// целиком (а не метим прочитанным), чтобы уникальный индекс note_reminder
	// освободился и при наступлении нового remind_at воркер создал свежее.
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM analytics.notifications
		 WHERE id = $1 AND enterprise_id = $2`,
		n.ID, enterpriseID); err != nil {
		return nil, fmt.Errorf("snooze remove reminder notification: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("snooze commit: %w", err)
	}

	s.logAuditBestEffort(ctx, enterpriseID, actor, AuditNoteReminderSnoozed, EntityNote, *n.RelatedEntityID,
		map[string]any{"remind_at": remindAt.UTC().Format(time.RFC3339)})

	return map[string]any{"ok": true, "remindAt": remindAt.UTC().Format(time.RFC3339)}, nil
}

// logAuditBestEffort пишет запись в журнал в отдельной транзакции. Ошибка
// журналирования логируется и не влияет на уже совершённую мутацию.
func (s *Service) logAuditBestEffort(ctx context.Context, enterpriseID string,
	actor ActorContext, action, entityType, entityID string, details map[string]any) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		slog.Error("[notification] журнал skip", "action", action, "error", err)
		return
	}
	if err := s.logAudit(ctx, tx, enterpriseID, actor, action, entityType, entityID, details); err != nil {
		_ = tx.Rollback()
		slog.Error("[notification] журнал best-effort", "action", action, "error", err)
		return
	}
	if err := tx.Commit(); err != nil {
		slog.Error("[notification] журнал commit", "action", action, "error", err)
	}
}

// logAudit пишет запись в журнал операций в рамках транзакции (pattern hr).
func (s *Service) logAudit(ctx context.Context, tx *sql.Tx, enterpriseID string,
	actor ActorContext, action, entityType, entityID string, details map[string]any) error {

	entry := &audit.AuditLogEntry{
		EnterpriseID: enterpriseID,
		Action:       action,
		EntityType:   entityType,
		Details:      details,
		IPAddress:    actor.ClientIP,
		UserAgent:    actor.UserAgent,
	}
	if actor.UserID != "" {
		entry.ActorUserID = &actor.UserID
	}
	if actor.Role != "" {
		entry.ActorRole = &actor.Role
	}
	if entityID != "" {
		entry.EntityID = &entityID
	}
	if err := audit.LogAudit(ctx, tx, entry); err != nil {
		return fmt.Errorf("запись в журнал операций: %w", err)
	}
	return nil
}

// visibleTo проверяет, что уведомление видимо пользователю из actor.
func visibleTo(n *Notification, actor ActorContext) bool {
	if n.TargetUserID != nil {
		return actor.UserID != "" && *n.TargetUserID == actor.UserID
	}
	return actor.Role != "" && n.TargetRole == actor.Role
}
