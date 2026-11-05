//go:build saas

package saas

import (
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Tenant represents a SaaS tenant/organization.
type Tenant struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Plan      string    `json:"plan"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Tenant constants (plan codes are declared in plans.go).
const (
	TenantActive    = "active"
	TenantSuspended = "suspended"
	TenantCanceled  = "canceled"
)

// CreateTenant creates a new tenant and its default subscription.
func (db *DB) CreateTenant(name, plan string) (*Tenant, error) {
	if name == "" {
		return nil, errors.New("tenant name is required")
	}
	if plan == "" {
		plan = PlanFree
	}
	t := &Tenant{
		ID:        uuid.New().String(),
		Name:      name,
		Plan:      plan,
		Status:    TenantActive,
		CreatedAt: now(),
		UpdatedAt: now(),
	}
	_, err := db.Exec(
		`INSERT INTO tenants (id, name, plan, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		t.ID, t.Name, t.Plan, t.Status, t.CreatedAt, t.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	// Create default subscription
	if err := db.createDefaultSubscription(t.ID, plan); err != nil {
		return nil, err
	}
	// Create default quotas
	if err := db.createDefaultQuotas(t.ID, plan); err != nil {
		return nil, err
	}
	return t, nil
}

// GetTenant retrieves a tenant by ID.
func (db *DB) GetTenant(id string) (*Tenant, error) {
	t := &Tenant{}
	err := db.QueryRow(
		`SELECT id, name, plan, status, created_at, updated_at FROM tenants WHERE id = ?`, id,
	).Scan(&t.ID, &t.Name, &t.Plan, &t.Status, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("tenant not found")
	}
	return t, err
}

// GetTenantByName retrieves a tenant by name.
func (db *DB) GetTenantByName(name string) (*Tenant, error) {
	t := &Tenant{}
	err := db.QueryRow(
		`SELECT id, name, plan, status, created_at, updated_at FROM tenants WHERE name = ?`, name,
	).Scan(&t.ID, &t.Name, &t.Plan, &t.Status, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("tenant not found")
	}
	return t, err
}

// ListTenants returns all tenants.
func (db *DB) ListTenants() ([]*Tenant, error) {
	rows, err := db.Query(`SELECT id, name, plan, status, created_at, updated_at FROM tenants ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*Tenant
	for rows.Next() {
		t := &Tenant{}
		if err := rows.Scan(&t.ID, &t.Name, &t.Plan, &t.Status, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		result = append(result, t)
	}
	return result, nil
}

// UpdateTenantPlan updates a tenant's plan.
func (db *DB) UpdateTenantPlan(id, plan string) error {
	_, err := db.Exec(`UPDATE tenants SET plan = ?, updated_at = ? WHERE id = ?`, plan, now(), id)
	return err
}

// UpdateTenantStatus updates a tenant's status.
func (db *DB) UpdateTenantStatus(id, status string) error {
	_, err := db.Exec(`UPDATE tenants SET status = ?, updated_at = ? WHERE id = ?`, status, now(), id)
	return err
}

// DeleteTenant deletes a tenant and all associated data (CASCADE).
func (db *DB) DeleteTenant(id string) error {
	_, err := db.Exec(`DELETE FROM tenants WHERE id = ?`, id)
	return err
}
