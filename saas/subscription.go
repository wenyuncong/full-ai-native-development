//go:build saas

package saas

import (
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Subscription statuses.
const (
	SubActive    = "active"
	SubPastDue   = "past_due"
	SubCanceled  = "canceled"
	SubIncomplete = "incomplete"
)

// Subscription represents a tenant's subscription.
type Subscription struct {
	ID                 string     `json:"id"`
	TenantID           string     `json:"tenantId"`
	Plan               string     `json:"plan"`
	Status             string     `json:"status"`
	CurrentPeriodStart *time.Time `json:"currentPeriodStart,omitempty"`
	CurrentPeriodEnd   *time.Time `json:"currentPeriodEnd,omitempty"`
	CancelAtPeriodEnd  bool       `json:"cancelAtPeriodEnd"`
	CreatedAt          time.Time  `json:"createdAt"`
	UpdatedAt          time.Time  `json:"updatedAt"`
}

// Plan definitions with limits (contract enum: free / standard / pro).
var PlanLimits = map[string]map[string]int{
	PlanFree: {
		"users":      5,
		"missions":   10,
		"api_calls":  1000,
		"storage_mb": 100,
	},
	PlanStandard: {
		"users":      20,
		"missions":   50,
		"api_calls":  10000,
		"storage_mb": 2000,
	},
	PlanPro: {
		"users":      50,
		"missions":   100,
		"api_calls":  50000,
		"storage_mb": 5000,
	},
}

// Plan prices in cents (CNY).
var PlanPrices = map[string]int{
	PlanFree:     0,
	PlanStandard: 4900, // ¥49/month
	PlanPro:      9900, // ¥99/month
}

func (db *DB) createDefaultSubscription(tenantID, plan string) error {
	now := now()
	sub := &Subscription{
		ID:                uuid.New().String(),
		TenantID:          tenantID,
		Plan:              plan,
		Status:            SubActive,
		CancelAtPeriodEnd: false,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if plan != PlanFree {
		start := now
		end := now.AddDate(0, 1, 0)
		sub.CurrentPeriodStart = &start
		sub.CurrentPeriodEnd = &end
	}
	_, err := db.Exec(
		`INSERT INTO subscriptions (id, tenant_id, plan, status, current_period_start, current_period_end, cancel_at_period_end, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sub.ID, sub.TenantID, sub.Plan, sub.Status, sub.CurrentPeriodStart, sub.CurrentPeriodEnd, sub.CancelAtPeriodEnd, sub.CreatedAt, sub.UpdatedAt,
	)
	return err
}

// GetSubscription retrieves a tenant's subscription.
func (db *DB) GetSubscription(tenantID string) (*Subscription, error) {
	s := &Subscription{}
	var periodStart, periodEnd sql.NullTime
	err := db.QueryRow(
		`SELECT id, tenant_id, plan, status, current_period_start, current_period_end, cancel_at_period_end, created_at, updated_at FROM subscriptions WHERE tenant_id = ?`,
		tenantID,
	).Scan(&s.ID, &s.TenantID, &s.Plan, &s.Status, &periodStart, &periodEnd, &s.CancelAtPeriodEnd, &s.CreatedAt, &s.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("subscription not found")
	}
	if periodStart.Valid {
		t := periodStart.Time
		s.CurrentPeriodStart = &t
	}
	if periodEnd.Valid {
		t := periodEnd.Time
		s.CurrentPeriodEnd = &t
	}
	return s, err
}

// UpdateSubscriptionPlan changes a tenant's plan.
func (db *DB) UpdateSubscriptionPlan(tenantID, plan string) error {
	now := now()
	_, err := db.Exec(`UPDATE subscriptions SET plan = ?, status = ?, updated_at = ? WHERE tenant_id = ?`, plan, SubActive, now, tenantID)
	if err != nil {
		return err
	}
	_, err = db.Exec(`UPDATE tenants SET plan = ?, updated_at = ? WHERE id = ?`, plan, now, tenantID)
	if err != nil {
		return err
	}
	// Update quotas for new plan
	return db.updateQuotasForPlan(tenantID, plan)
}

// CancelSubscription cancels a tenant's subscription at period end.
func (db *DB) CancelSubscription(tenantID string) error {
	_, err := db.Exec(`UPDATE subscriptions SET cancel_at_period_end = 1, updated_at = ? WHERE tenant_id = ?`, now(), tenantID)
	return err
}
