package notification

import (
	"context"
	"log"
	"log/slog"
	"strings"
	"time"

	"bbs-aptcms/backend/internal/audit"
)

// Worker — периодическая фоновая задача срабатывания напоминаний из заметок и
// очистки устаревших уведомлений (ретенция 90 дней, п. 4.2.9).
type Worker struct {
	repo     *Repository
	email    EmailSender
	interval time.Duration
}

// NewWorker создаёт Worker. interval — период опроса БД (например, 30 с).
func NewWorker(repo *Repository, email EmailSender, interval time.Duration) *Worker {
	if email == nil {
		email = StubEmailSender{}
	}
	if interval <= 0 {
		interval = 30 * time.Second
	}
	return &Worker{repo: repo, email: email, interval: interval}
}

// Run запускает цикл срабатываний до отмены ctx. Первый проход — сразу.
func (w *Worker) Run(ctx context.Context) {
	log.Printf("[notification] воркер запущен, интервал %s", w.interval)
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	w.fire(ctx)
	for {
		select {
		case <-ctx.Done():
			log.Println("[notification] воркер остановлен")
			return
		case <-ticker.C:
			w.fire(ctx)
		}
	}
}

// fire выполняет один проход: созревшие напоминания и очистку устаревших.
func (w *Worker) fire(ctx context.Context) {
	if err := w.ProcessOnce(ctx); err != nil {
		slog.Error("[notification] ошибка прохода воркера", "error", err)
	}
}

// ProcessOnce срабатывает созревшие напоминания и удаляет уведомления с истёкшим
// сроком хранения. Идемпотентно: повторный тик не создаёт дубликатов.
func (w *Worker) ProcessOnce(ctx context.Context) error {
	due, err := w.repo.ListDueNotes(ctx, 1000)
	if err != nil {
		return err
	}

	for _, dn := range due {
		created, err := w.repo.CreateNoteReminder(ctx, dn)
		if err != nil {
			slog.Error("[notification] напоминание не создано", "reminder_id", dn.ID, "error", err)
			continue
		}
		if !created {
			// Уведомление уже создано прежним тиком — только переводим в overdue.
			_ = w.repo.MarkNoteOverdue(ctx, dn.ID)
			continue
		}
		_ = w.repo.MarkNoteOverdue(ctx, dn.ID)
		w.notifyAuthor(ctx, dn)
	}

	if n, err := w.repo.DeleteExpired(ctx); err != nil {
		slog.Error("[notification] очистка устаревших уведомлений", "error", err)
	} else if n > 0 {
		log.Printf("[notification] удалено устаревших уведомлений: %d", n)
	}
	return nil
}

// notifyAuthor фиксирует факт срабатывания напоминания в журнале операций
// (системное действие — автор null) и отправляет email автору через канал.
func (w *Worker) notifyAuthor(ctx context.Context, dn DueNote) {
	if strings.TrimSpace(dn.AuthorEmail) != "" {
		body := "Сработало напоминание по заметке:\n\n" + truncateText(dn.Text, 2000)
		if err := w.email.Send(ctx, EmailMessage{
			To:      dn.AuthorEmail,
			Subject: "Напоминание по заметке",
			Body:    body,
		}); err != nil {
			slog.Error("[notification] email (напоминание)", "reminder_id", dn.ID, "error", err)
		}
	} else {
		log.Printf("[notification] email skip (напоминание %s): у автора нет адреса", dn.ID)
	}

	tx, err := w.repo.BeginTx(ctx)
	if err != nil {
		slog.Error("[notification] журнал: начало транзакции", "reminder_id", dn.ID, "error", err)
		return
	}
	defer tx.Rollback()
	entry := &audit.AuditLogEntry{
		EnterpriseID: dn.EnterpriseID,
		Action:       AuditNoteNotified,
		EntityType:   EntityNote,
		Details:      map[string]any{"source": "note_reminder"},
	}
	entityID := dn.ID
	entry.EntityID = &entityID
	if err := audit.LogAudit(ctx, tx, entry); err != nil {
		slog.Error("[notification] журнал: запись", "reminder_id", dn.ID, "error", err)
		return
	}
	if err := tx.Commit(); err != nil {
		slog.Error("[notification] журнал: commit", "reminder_id", dn.ID, "error", err)
	}
}
