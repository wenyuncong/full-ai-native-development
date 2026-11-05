//go:build saas

package saas

import (
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Quota represents a resource limit for a tenant.
type Quota struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenantId"`
	Resource  string    `json:"resource"`
	Limit     int       `json:"limit"`
	Period    string    `json:"period"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Period types.
const (
	PeriodMonthly = "monthly"
	PeriodDaily   = "daily"
	PeriodTotal   = "total"
)

func (db *DB) createDefaultQuotas(tenantID, plan string) error {
	limits, ok := PlanLimits[plan]
	if !ok {
		limits = PlanLimits[PlanFree]
	}
	for resource, limit := range limits {
		period := PeriodMonthly
		if resource == "users" || resource == "storage_mb" {
			period = PeriodTotal
		}
		if err := db.SetQuota(tenantID, resource, limit, period); err != nil {
			return err
		}
	}
	return nil
}

func (db *DB) updateQuotasForPlan(tenantID, plan string) error {
	limits, ok := PlanLimits[plan]
	if !ok {
		limits = PlanLimits[PlanFree]
	}
	for resource, limit := range limits {
		period := PeriodMonthly
		if resource == "users" || resource == "storage_mb" {
			period = PeriodTotal
		}
		if err := db.SetQuota(tenantID, resource, limit, period); err != nil {
			return err
		}
	}
	return nil
}

// SetQuota creates or updates a quota for a tenant.
func (db *DB) SetQuota(tenantID, resource string, limit int, period string) error {
	now := now()
	// Try update first
	result, err := db.Exec(
		`UPDATE quotas SET quota_limit = ?, updated_at = ? WHERE tenant_id = ? AND resource = ? AND period = ?`,
		limit, now, tenantID, resource, period,
	)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		_, err = db.Exec(
			`INSERT INTO quotas (id, tenant_id, resource, quota_limit, period, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			uuid.New().String(), tenantID, resource, limit, period, now, now,
		)
	}
	return err
}

// GetQuota retrieves a specific quota.
func (db *DB) GetQuota(tenantID, resource, period string) (*Quota, error) {
	q := &Quota{}
	err := db.QueryRow(
		`SELECT id, tenant_id, resource, quota_limit, period, created_at, updated_at FROM quotas WHERE tenant_id = ? AND resource = ? AND period = ?`,
		tenantID, resource, period,
	).Scan(&q.ID, &q.TenantID, &q.Resource, &q.Limit, &q.Period, &q.CreatedAt, &q.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("quota not found")
	}
	return q, err
}

// ListQuotas returns all quotas for a tenant.
func (db *DB) ListQuotas(tenantID string) ([]*Quota, error) {
	rows, err := db.Query(
		`SELECT id, tenant_id, resource, quota_limit, period, created_at, updated_at FROM quotas WHERE tenant_id = ? ORDER BY resource`,
		tenantID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*Quota
	for rows.Next() {
		q := &Quota{}
		if err := rows.Scan(&q.ID, &q.TenantID, &q.Resource, &q.Limit, &q.Period, &q.CreatedAt, &q.UpdatedAt); err != nil {
			return nil, err
		}
		result = append(result, q)
	}
	return result, nil
}

// CheckQuota checks if a tenant has exceeded a quota. Returns (allowed, limit, current).
func (db *DB) CheckQuota(tenantID, resource string) (bool, int, int, error) {
	period := PeriodMonthly
	if resource == "users" || resource == "storage_mb" {
		period = PeriodTotal
	}
	q, err := db.GetQuota(tenantID, resource, period)
	if err != nil {
		return true, 0, 0, nil // no quota = unlimited
	}
	if q.Limit == 0 {
		return true, 0, 0, nil // 0 = unlimited
	}
	current, err := db.GetCurrentUsage(tenantID, resource, period)
	if err != nil {
		return false, q.Limit, 0, err
	}
	return current < q.Limit, q.Limit, current, nil
}
