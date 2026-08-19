// Package audit предоставляет shared kernel для аудита действий пользователей.
package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// AuditLogEntry (auth.audit_log) — запись журнала аудита.
type AuditLogEntry struct {
	EnterpriseID string
	ActorUserID  *string
	ActorRole    *string
	Action       string
	EntityType   string
	EntityID     *string
	Details      map[string]any
	IPAddress    string
	UserAgent    string
}

// LogAudit записывает запись в журнал аудита.
func LogAudit(ctx context.Context, tx *sql.Tx, entry *AuditLogEntry) error {
	if tx == nil {
		return fmt.Errorf("tx is nil")
	}

	detailsBytes, err := json.Marshal(entry.Details)
	if err != nil {
		return fmt.Errorf("LogAudit marshal details: %w", err)
	}

	var ipAddr sql.NullString
	if entry.IPAddress != "" {
		ipAddr.String = entry.IPAddress
		ipAddr.Valid = true
	}

	q := `
		INSERT INTO auth.audit_log
			(enterprise_id, actor_user_id, actor_role, action, entity_type, entity_id, details, ip_address, user_agent)
		VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9)
	`
	_, err = tx.ExecContext(ctx, q,
		entry.EnterpriseID, entry.ActorUserID, entry.ActorRole,
		entry.Action, entry.EntityType, entry.EntityID,
		detailsBytes, ipAddr, entry.UserAgent)
	return err
}