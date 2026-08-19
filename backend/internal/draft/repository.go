package draft

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// Repository обеспечивает доступ к user_draft_workspace.
type Repository struct {
	db *sql.DB
}

// NewRepository создаёт Repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// GetWorkspace возвращает черновик пользователя. Возвращает (nil, nil), если
// черновика ещё нет.
func (r *Repository) GetWorkspace(ctx context.Context, userID string) (*Workspace, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	var ws Workspace
	err := r.db.QueryRowContext(ctx,
		`SELECT user_id, data, ai_generations_used FROM auth.user_draft_workspace WHERE user_id = $1`,
		userID).Scan(&ws.UserID, &ws.Data, &ws.AIGenerationsUsed)
	if err == sql.ErrNoRows {
		return &Workspace{UserID: userID, Data: []byte("{}")}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetWorkspace: %w", err)
	}
	return &ws, nil
}

// UpsertWorkspace сохраняет черновик пользователя (вставка или обновление).
func (r *Repository) UpsertWorkspace(ctx context.Context, userID string, data []byte) error {
	if r.db == nil {
		return fmt.Errorf("БД не инициализирована")
	}
	if len(data) == 0 {
		data = []byte("{}")
	}
	q := `INSERT INTO auth.user_draft_workspace (user_id, data)
	      VALUES ($1, $2)
	      ON CONFLICT (user_id)
	      DO UPDATE SET data = EXCLUDED.data, updated_at = NOW()`
	_, err := r.db.ExecContext(ctx, q, userID, string(data))
	if err != nil {
		return fmt.Errorf("UpsertWorkspace: %w", err)
	}
	return nil
}

// IncrementAIGenerations увеличивает счётчик ИИ-генераций и возвращает новое
// значение (лимит «Попробовать» — жёсткие 3 генерации).
func (r *Repository) IncrementAIGenerations(ctx context.Context, userID string) (int, error) {
	if r.db == nil {
		return 0, fmt.Errorf("БД не инициализирована")
	}
	var n int
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO auth.user_draft_workspace (user_id, ai_generations_used)
		 VALUES ($1, 1)
		 ON CONFLICT (user_id)
		 DO UPDATE SET ai_generations_used = auth.user_draft_workspace.ai_generations_used + 1
		 RETURNING ai_generations_used`,
		userID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("IncrementAIGenerations: %w", err)
	}
	return n, nil
}

// DeleteWorkspaceTx удаляет черновик пользователя внутри транзакции
// (вызывается при привязке, после материализации).
func (r *Repository) DeleteWorkspaceTx(ctx context.Context, tx *sql.Tx, userID string) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}
	_, err := tx.ExecContext(ctx,
		`DELETE FROM auth.user_draft_workspace WHERE user_id = $1`, userID)
	if err != nil {
		return fmt.Errorf("DeleteWorkspaceTx: %w", err)
	}
	return nil
}

// MarshalPayload сериализует черновик в JSONB для сохранения.
func MarshalPayload(p *Payload) ([]byte, error) {
	return json.Marshal(p)
}

// DeleteStaleDraftUsers удаляет draft-аккаунты без активности дольше days дней
// (вместе с черновиками по ON DELETE CASCADE). Возвращает число удалённых.
func (r *Repository) DeleteStaleDraftUsers(ctx context.Context, days int) (int, error) {
	if r.db == nil {
		return 0, fmt.Errorf("БД не инициализирована")
	}
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM auth.users
		 WHERE status = 'draft'
		   AND COALESCE(
		         (SELECT updated_at FROM auth.user_draft_workspace w WHERE w.user_id = auth.users.id),
		         created_at) < NOW() - make_interval(days => $1)`,
		days)
	if err != nil {
		return 0, fmt.Errorf("DeleteStaleDraftUsers: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// DeleteExpiredOTPCodes удаляет просроченные (в т.ч. неиспользованные) коды.
// Возвращает число удалённых.
func (r *Repository) DeleteExpiredOTPCodes(ctx context.Context) (int, error) {
	if r.db == nil {
		return 0, fmt.Errorf("БД не инициализирована")
	}
	res, err := r.db.ExecContext(ctx, `DELETE FROM auth.otp_codes WHERE expires_at < NOW()`)
	if err != nil {
		return 0, fmt.Errorf("DeleteExpiredOTPCodes: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}
