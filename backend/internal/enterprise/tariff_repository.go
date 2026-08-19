package enterprise

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

func (r *Repository) ListActivePaidTariffs(ctx context.Context) ([]*Tariff, error) {
	if r.db == nil {
		return nil, fmt.Errorf("БД не инициализирована")
	}
	q := `SELECT id, name, max_employees, max_storage_mb, max_campaigns_per_month,
	       max_ai_generations, period_months, price_rub, is_trial, is_active, created_at
	       FROM enterprise.tariffs WHERE is_active = TRUE AND is_trial = FALSE ORDER BY price_rub ASC`
	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("ListActivePaidTariffs: %w", err)
	}
	defer rows.Close()
	items := make([]*Tariff, 0)
	for rows.Next() {
		t := &Tariff{}
		if err := rows.Scan(&t.ID, &t.Name, &t.MaxEmployees, &t.MaxStorageMB, &t.MaxCampaignsPerMonth,
			&t.MaxAIGenerations, &t.PeriodMonths, &t.PriceRub, &t.IsTrial, &t.IsActive, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan: %w", err)
		}
		items = append(items, t)
	}
	return items, rows.Err()
}

func (r *Repository) CountActiveEmployees(ctx context.Context, enterpriseID string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM hr.employees WHERE enterprise_id = $1 AND status = 'active'`, enterpriseID).Scan(&n)
	return n, err
}

func (r *Repository) CountCampaignsThisMonth(ctx context.Context, enterpriseID string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM campaigns.campaigns WHERE enterprise_id = $1 AND status <> 'draft' AND created_at >= date_trunc('month', NOW())`, enterpriseID).Scan(&n)
	return n, err
}

func (r *Repository) CountAIGenerationsThisMonth(ctx context.Context, enterpriseID string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM content.ai_generation_log WHERE enterprise_id = $1 AND created_at >= date_trunc('month', NOW())`, enterpriseID).Scan(&n)
	return n, err
}

func (r *Repository) EndSubscription(ctx context.Context, tx *sql.Tx, subID string, endsAt time.Time) error {
	_, err := tx.ExecContext(ctx, `UPDATE enterprise.subscriptions SET ends_at = $2 WHERE id = $1`, subID, endsAt)
	return err
}

func (r *Repository) UpdateSubscriptionAutoRenew(ctx context.Context, tx *sql.Tx, subID string, autoRenew bool) error {
	_, err := tx.ExecContext(ctx, `UPDATE enterprise.subscriptions SET auto_renew = $2 WHERE id = $1`, subID, autoRenew)
	return err
}

func (r *Repository) UpdateEnterpriseBilling(ctx context.Context, tx *sql.Tx, id string, subscriptionEndsAt time.Time, autoRenew bool) error {
	_, err := tx.ExecContext(ctx, `UPDATE enterprise.enterprises SET subscription_ends_at = $2, trial_ends_at = NULL, auto_renew = $3, read_only_until = NULL WHERE id = $1`, id, subscriptionEndsAt, autoRenew)
	return err
}

func (r *Repository) UpdateEnterpriseAutoRenew(ctx context.Context, tx *sql.Tx, id string, autoRenew bool) error {
	_, err := tx.ExecContext(ctx, `UPDATE enterprise.enterprises SET auto_renew = $2 WHERE id = $1`, id, autoRenew)
	return err
}
