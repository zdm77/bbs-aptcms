package notification

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Repository предоставляет доступ к данным уведомлений (schema analytics).
type Repository struct {
	db *sql.DB
}

// NewRepository создаёт Repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// BeginTx открывает транзакцию для мутаций, требующих записи в журнал операций.
func (r *Repository) BeginTx(ctx context.Context) (*sql.Tx, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	return r.db.BeginTx(ctx, nil)
}

// BEGIN helpers for notification scan
// ─────────────────────────────────────────────────────────────────────────

// notificationCols — колонки для SELECT центра уведомлений. target_user_id
// отдаём как текст (NULL — широковещательное уведомление всем роли).
const notificationCols = `
	n.id::text, n.enterprise_id::text, n.target_role::text,
	COALESCE(n.target_user_id::text, ''),
	n.notification_type::text, n.title, n.body, n.is_read,
	COALESCE(n.related_entity_type::text, ''), COALESCE(n.related_entity_id::text, ''),
	COALESCE(n.department_id::text, ''),
	COALESCE(n.quick_actions::text, '[]'),
	n.created_at, n.read_at, n.expires_at, rn.remind_at`

const notificationFrom = `
	FROM analytics.notifications n
	LEFT JOIN hr.notes rn
	  ON rn.id = n.related_entity_id
	 AND n.related_entity_type = 'note'
	 AND n.notification_type = 'note_reminder'`

// scanNotification сканирует строку в Notification.
func scanNotification(sc interface{ Scan(...any) error }) (*Notification, error) {
	var n Notification
	var targetUserID, relType, relID, deptID, qaRaw string
	var readAt sql.NullTime
	var remindAt sql.NullTime
	err := sc.Scan(
		&n.ID, &n.EnterpriseID, &n.TargetRole,
		&targetUserID,
		&n.Type, &n.Title, &n.Body, &n.IsRead,
		&relType, &relID, &deptID,
		&qaRaw,
		&n.CreatedAt, &readAt, &n.ExpiresAt, &remindAt,
	)
	if err != nil {
		return nil, err
	}
	n.TargetUserID = strPtrOrNil(targetUserID)
	n.RelatedEntityType = strPtrOrNil(relType)
	n.RelatedEntityID = strPtrOrNil(relID)
	n.DepartmentID = strPtrOrNil(deptID)
	if readAt.Valid {
		n.ReadAt = &readAt.Time
	}
	if remindAt.Valid {
		n.RemindAt = &remindAt.Time
	}
	if strings.TrimSpace(qaRaw) != "" && qaRaw != "[]" {
		_ = json.Unmarshal([]byte(qaRaw), &n.QuickActions)
	}
	if n.QuickActions == nil {
		n.QuickActions = []QuickAction{}
	}
	return &n, nil
}

func strPtrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ─────────────────────────────────────────────────────────────────────────
// Чтение центра уведомлений
// ─────────────────────────────────────────────────────────────────────────

// List возвращает страницу уведомлений, видимых пользователю.
// Видимость: уведомления адресованные пользователю (target_user_id), либо
// широковещательные на его роль (target_user_id IS NULL AND target_role).
func (r *Repository) List(ctx context.Context, enterpriseID, userID, role string, f NotificationFilter) (*NotificationList, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	if f.Page < 1 {
		f.Page = 1
	}
	if f.Limit < 1 {
		f.Limit = 20
	}
	if f.Limit > 200 {
		f.Limit = 200
	}

	// visibility-условие
	args := []any{enterpriseID}
	conds := []string{"n.enterprise_id = $1"}
	if userID != "" && role != "" {
		conds = append(conds, "(n.target_user_id = $"+strconv.Itoa(len(args)+1)+" OR (n.target_user_id IS NULL AND n.target_role = $"+strconv.Itoa(len(args)+2)+"))")
		args = append(args, userID, role)
	}

	add := func(cond string, val any) {
		args = append(args, val)
		conds = append(conds, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if f.Type != "" {
		add("n.notification_type = ?::analytics.notification_type", f.Type)
	}
	if f.IsRead != nil {
		add("n.is_read = ?", *f.IsRead)
	}
	if f.DepartmentID != "" {
		add("n.department_id = ?::uuid", f.DepartmentID)
	}
	if f.CampaignID != "" {
		add("n.related_entity_type = 'campaign' AND n.related_entity_id = ?::uuid", f.CampaignID)
	}
	if f.Search != "" {
		add("(n.title ILIKE ? OR n.body ILIKE ?)", "%"+f.Search+"%")
	}
	if f.From != nil {
		add("n.created_at >= ?", *f.From)
	}
	if f.To != nil {
		add("n.created_at <= ?", *f.To)
	}
	if f.Since != nil {
		add("n.created_at > ?", *f.Since)
	}

	where := " WHERE " + strings.Join(conds, " AND ")

	var total int
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) "+notificationFrom+where, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("notification count: %w", err)
	}

	offset := (f.Page - 1) * f.Limit
	queryParams := append(append([]any{}, args...), f.Limit, offset)
	q := "SELECT " + notificationCols + notificationFrom + where +
		" ORDER BY n.created_at DESC LIMIT $" + strconv.Itoa(len(args)+1) + " OFFSET $" + strconv.Itoa(len(args)+2)

	rows, err := r.db.QueryContext(ctx, q, queryParams...)
	if err != nil {
		return nil, fmt.Errorf("notification list: %w", err)
	}
	defer rows.Close()

	items := make([]Notification, 0)
	for rows.Next() {
		n, err := scanNotification(rows)
		if err != nil {
			return nil, fmt.Errorf("notification scan: %w", err)
		}
		items = append(items, *n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("notification rows: %w", err)
	}

	var unread int
	if userID != "" && role != "" {
		_ = r.db.QueryRowContext(ctx,
			"SELECT COUNT(*) "+notificationFrom+where+" AND n.is_read = FALSE",
			args...).Scan(&unread)
	} else {
		_ = r.db.QueryRowContext(ctx,
			"SELECT COUNT(*) "+notificationFrom+where+" AND n.is_read = FALSE",
			args...).Scan(&unread)
	}

	return &NotificationList{Items: items, Total: total, Page: f.Page, Limit: f.Limit, UnreadCount: unread}, nil
}

// UnreadStats возвращает счётчики непрочитанных по группам центра (п. 4.2.9).
func (r *Repository) UnreadStats(ctx context.Context, enterpriseID, userID, role string) (*UnreadStats, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	args := []any{enterpriseID}
	conds := []string{"n.enterprise_id = $1", "n.is_read = FALSE"}
	if userID != "" && role != "" {
		conds = append(conds, "(n.target_user_id = $"+strconv.Itoa(len(args)+1)+" OR (n.target_user_id IS NULL AND n.target_role = $"+strconv.Itoa(len(args)+2)+"))")
		args = append(args, userID, role)
	}
	where := " WHERE " + strings.Join(conds, " AND ")

	// Группы вычисляем в Go (GroupOf) — здесь только выборка типов.
	q := "SELECT n.notification_type::text, COUNT(*) " + notificationFrom + where + " GROUP BY n.notification_type"
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("notification stats: %w", err)
	}
	defer rows.Close()

	stats := &UnreadStats{}
	for rows.Next() {
		var t string
		var cnt int
		if err := rows.Scan(&t, &cnt); err != nil {
			return nil, fmt.Errorf("notification stats scan: %w", err)
		}
		stats.Total += cnt
		switch GroupOf(t) {
		case GroupEscalations:
			stats.Escalations += cnt
		case GroupAppeals:
			stats.Appeals += cnt
		case GroupReminders:
			stats.Reminders += cnt
		default:
			stats.Other += cnt
		}
	}
	return stats, rows.Err()
}

// Get возвращает уведомление по id и предприятию, либо nil.
func (r *Repository) Get(ctx context.Context, enterpriseID, id string) (*Notification, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	q := "SELECT " + notificationCols + notificationFrom + " WHERE n.id = $1 AND n.enterprise_id = $2"
	n, err := scanNotification(r.db.QueryRowContext(ctx, q, id, enterpriseID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("notification get: %w", err)
	}
	return n, nil
}

// ─────────────────────────────────────────────────────────────────────────
// Отметка прочитанным
// ─────────────────────────────────────────────────────────────────────────

// MarkRead помечает уведомление прочитанным (идемпотентно).
func (r *Repository) MarkRead(ctx context.Context, enterpriseID, id, userID string) error {
	if r.db == nil {
		return fmt.Errorf("БД не инициализирована")
	}
	q := `UPDATE analytics.notifications
	      SET is_read = TRUE, read_at = COALESCE(read_at, NOW())
	      WHERE id = $1 AND enterprise_id = $2
	        AND (target_user_id = $3 OR target_user_id IS NULL)`
	res, err := r.db.ExecContext(ctx, q, id, enterpriseID, userID)
	if err != nil {
		return fmt.Errorf("notification mark-read: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// MarkAllRead помечает все видимые уведомления пользователя прочитанными.
func (r *Repository) MarkAllRead(ctx context.Context, tx *sql.Tx, enterpriseID, userID, role string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	q := `UPDATE analytics.notifications
	      SET is_read = TRUE, read_at = COALESCE(read_at, NOW())
	      WHERE enterprise_id = $1 AND is_read = FALSE
	        AND (target_user_id = $2 OR (target_user_id IS NULL AND target_role = $3))`
	_, err := tx.ExecContext(ctx, q, enterpriseID, userID, role)
	if err != nil {
		return fmt.Errorf("notification mark-all-read: %w", err)
	}
	return nil
}

// ─────────────────────────────────────────────────────────────────────────
// Напоминания из заметок (worker)
// ─────────────────────────────────────────────────────────────────────────

// ListDueNotes возвращает активные заметки со сработавшим напоминанием.
// require now() считываем через БД, чтобы часы сервера и БД совпадали.
func (r *Repository) ListDueNotes(ctx context.Context, limit int) ([]DueNote, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	if limit < 1 {
		limit = 1000
	}
	q := `SELECT n.id::text, n.enterprise_id::text,
	             COALESCE(n.author_user_id::text, ''),
	             COALESCE(n.department_id::text, ''),
	             n.text,
	             COALESCE(u.email, '')
	      FROM hr.notes n
	      LEFT JOIN auth.users u ON u.id = n.author_user_id
	      WHERE n.status = 'active' AND n.remind_at IS NOT NULL AND n.remind_at <= NOW()
	      ORDER BY n.remind_at ASC
	      LIMIT $1`
	rows, err := r.db.QueryContext(ctx, q, limit)
	if err != nil {
		return nil, fmt.Errorf("due notes: %w", err)
	}
	defer rows.Close()

	items := make([]DueNote, 0)
	for rows.Next() {
		var dn DueNote
		var author, dept string
		if err := rows.Scan(&dn.ID, &dn.EnterpriseID, &author, &dept, &dn.Text, &dn.AuthorEmail); err != nil {
			return nil, fmt.Errorf("due notes scan: %w", err)
		}
		dn.AuthorUserID = strPtrOrNil(author)
		dn.DepartmentID = strPtrOrNil(dept)
		items = append(items, dn)
	}
	return items, rows.Err()
}

// CreateNoteReminder идемпотентно создаёт уведомление note_reminder по заметке.
// Возвращает created=true, если уведомление добавлено (ON CONFLICT DO NOTHING).
func (r *Repository) CreateNoteReminder(ctx context.Context, dn DueNote) (bool, error) {
	if r.db == nil {
		return false, fmt.Errorf("БД не инициализирована")
	}
	q := `INSERT INTO analytics.notifications
	      (enterprise_id, target_role, target_user_id, notification_type,
	       title, body, is_read, related_entity_type, related_entity_id,
	       department_id, quick_actions, created_at, expires_at)
	      VALUES ($1, $2, $3::uuid, $4, $5, $6, FALSE, 'note', $7::uuid,
	              $8::uuid, $9::jsonb, NOW(), NOW() + INTERVAL '90 days')
	      ON CONFLICT DO NOTHING`
	qa, _ := json.Marshal([]QuickAction{
		{Action: ActionOpenNote, Label: "Открыть заметку"},
		{Action: ActionSnoozeReminder, Label: "Отложить напоминание"},
	})
	targetRole := TargetHRSpecialist
	res, err := r.db.ExecContext(ctx, q,
		dn.EnterpriseID, targetRole, dn.AuthorUserID,
		TypeNoteReminder,
		"Напоминание по заметке",
		truncateText(dn.Text, 2000),
		dn.ID, dn.DepartmentID, qa,
	)
	if err != nil {
		return false, fmt.Errorf("create note reminder: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// MarkNoteOverdue переводит активную заметку в статус overdue.
func (r *Repository) MarkNoteOverdue(ctx context.Context, noteID string) error {
	if r.db == nil {
		return fmt.Errorf("БД не инициализирована")
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE hr.notes SET status = 'overdue' WHERE id = $1 AND status = 'active'`, noteID)
	if err != nil {
		return fmt.Errorf("mark note overdue: %w", err)
	}
	return nil
}

// SnoozeNoteReminder откладывает сработавшее напоминание: сдвигает remind_at
// вперёд и возвращает заметку в active (заодно снимает дату выполнения, если была).
func (r *Repository) SnoozeNoteReminder(ctx context.Context, tx *sql.Tx, noteID string, remindAt time.Time) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE hr.notes SET remind_at = $2, status = 'active',
		    completed_by = NULL, completed_at = NULL
		 WHERE id = $1 AND status <> 'completed'`, noteID, remindAt)
	if err != nil {
		return fmt.Errorf("snooze note reminder: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// DeleteExpired удаляет уведомления, срок хранения которых истёк (90 дней).
func (r *Repository) DeleteExpired(ctx context.Context) (int64, error) {
	if r.db == nil {
		return 0, fmt.Errorf("БД не инициализирована")
	}
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM analytics.notifications WHERE expires_at < NOW()`)
	if err != nil {
		return 0, fmt.Errorf("delete expired notifications: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// DeleteNoteReminders удаляет уведомления-напоминания для заметки. Вызывается
// из HR при удалении заметки, переносе срока напоминания или отметке выполненной —
// чтобы в центре уведомлений и на счетчике «колокольчика» не оставались устаревшие
// записи, а воркер мог создать свежее напоминание на новое время.
func DeleteNoteReminders(ctx context.Context, db *sql.DB, noteID string) (int64, error) {
	if db == nil {
		return 0, fmt.Errorf("БД не инициализирована")
	}
	res, err := db.ExecContext(ctx,
		`DELETE FROM analytics.notifications
		 WHERE notification_type = 'note_reminder'
		   AND related_entity_type = 'note'
		   AND related_entity_id = $1`, noteID)
	if err != nil {
		return 0, fmt.Errorf("delete note reminders: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

func truncateText(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes])
}
