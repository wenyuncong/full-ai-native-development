//go:build saas

package saas

import (
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Usage represents resource usage for a tenant in a period.
type Usage struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenantId"`
	Resource    string    `json:"resource"`
	Amount      int       `json:"amount"`
	Period      string    `json:"period"`
	PeriodStart time.Time `json:"periodStart"`
	PeriodEnd   time.Time `json:"periodEnd"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// periodRange returns the start and end of the current period.
func periodRange(period string) (time.Time, time.Time) {
	now := time.Now().UTC()
	switch period {
	case PeriodDaily:
		start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		return start, start.AddDate(0, 0, 1)
	case PeriodTotal:
		return time.Time{}, time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
	default: // monthly
		start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		return start, start.AddDate(0, 1, 0)
	}
}

// IncrementUsage increments usage for a resource. Creates the record if it doesn't exist.
func (db *DB) IncrementUsage(tenantID, resource string, amount int) error {
	period := PeriodMonthly
	if resource == "users" || resource == "storage_mb" {
		period = PeriodTotal
	}
	periodStart, periodEnd := periodRange(period)
	now := now()

	// Try update
	result, err := db.Exec(
		`UPDATE usage SET amount = amount + ?, updated_at = ? WHERE tenant_id = ? AND resource = ? AND period = ? AND period_start = ?`,
		amount, now, tenantID, resource, period, periodStart,
	)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		_, err = db.Exec(
			`INSERT INTO usage (id, tenant_id, resource, amount, period, period_start, period_end, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			uuid.New().String(), tenantID, resource, amount, period, periodStart, periodEnd, now, now,
		)
	}
	return err
}

// GetCurrentUsage retrieves current usage for a resource.
func (db *DB) GetCurrentUsage(tenantID, resource, period string) (int, error) {
	periodStart, _ := periodRange(period)
	var amount int
	err := db.QueryRow(
		`SELECT amount FROM usage WHERE tenant_id = ? AND resource = ? AND period = ? AND period_start = ?`,
		tenantID, resource, period, periodStart,
	).Scan(&amount)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return amount, err
}

// ListUsage returns all usage records for a tenant in the current period.
func (db *DB) ListUsage(tenantID string) ([]*Usage, error) {
	rows, err := db.Query(
		`SELECT id, tenant_id, resource, amount, period, period_start, period_end, created_at, updated_at FROM usage WHERE tenant_id = ? ORDER BY resource`,
		tenantID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*Usage
	for rows.Next() {
		u := &Usage{}
		if err := rows.Scan(&u.ID, &u.TenantID, &u.Resource, &u.Amount, &u.Period, &u.PeriodStart, &u.PeriodEnd, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		result = append(result, u)
	}
	return result, nil
}

// GetUsageWithQuota returns usage combined with quota limits for a tenant.
func (db *DB) GetUsageWithQuota(tenantID string) ([]map[string]any, error) {
	quotas, err := db.ListQuotas(tenantID)
	if err != nil {
		return nil, err
	}
	result := make([]map[string]any, 0, len(quotas))
	for _, q := range quotas {
		current, err := db.GetCurrentUsage(tenantID, q.Resource, q.Period)
		if err != nil {
			current = 0
		}
		result = append(result, map[string]any{
			"resource": q.Resource,
			"limit":    q.Limit,
			"current":  current,
			"period":   q.Period,
			"unlimited": q.Limit == 0,
		})
	}
	return result, nil
}
