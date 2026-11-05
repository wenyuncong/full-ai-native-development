//go:build saas

package saas

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Platform admin lifecycle / action enums (contract §1).
const (
	TenantBanned = "banned"
	PlatformActProvision = "provision"
	PlatformActSuspend   = "suspend"
	PlatformActResume    = "resume"
	PlatformActBan       = "ban"
	PlatformActSetPlan    = "set-plan"
	PlatformActSetQuota  = "set-quota"
)

// PlatformAdmin is a super-admin of the SaaS platform, fully separated from
// tenant users. PasswordHash/Salt are never exposed via JSON.
type PlatformAdmin struct {
	ID           string     `json:"id"`
	Username     string     `json:"username"`
	PasswordHash string     `json:"-"`
	Salt         string     `json:"-"`
	Active       bool       `json:"active"`
	CreatedAt    time.Time  `json:"createdAt"`
	LastLoginAt  *time.Time `json:"lastLoginAt,omitempty"`
}

// PlatformSession is an independent platform session. It is stored in its
// own table and is never interchangeable with tenant sessions.
type PlatformSession struct {
	Token     string    `json:"token"`
	AdminID   string    `json:"adminId"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// PlatformAudit records every platform write operation.
type PlatformAudit struct {
	ID         string    `json:"id"`
	AdminID    string    `json:"adminId"`
	Action     string    `json:"action"`
	TargetType string    `json:"targetType"`
	TargetID   string    `json:"targetId"`
	Detail     string    `json:"detail"`
	CreatedAt  time.Time `json:"createdAt"`
}

// EnsurePlatformTables idempotently creates the three platform tables in the
// same saas.db. It is safe to call on every startup.
func (db *DB) EnsurePlatformTables() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS platform_admins (
			id TEXT PRIMARY KEY,
			username TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			salt TEXT NOT NULL,
			active INTEGER NOT NULL DEFAULT 1,
			created_at DATETIME NOT NULL,
			last_login_at DATETIME
		)`,
		`CREATE TABLE IF NOT EXISTS platform_sessions (
			token TEXT PRIMARY KEY,
			admin_id TEXT NOT NULL REFERENCES platform_admins(id) ON DELETE CASCADE,
			created_at DATETIME NOT NULL,
			expires_at DATETIME NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS platform_audit (
			id TEXT PRIMARY KEY,
			admin_id TEXT NOT NULL,
			action TEXT NOT NULL,
			target_type TEXT NOT NULL,
			target_id TEXT NOT NULL,
			detail TEXT NOT NULL,
			created_at DATETIME NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_platform_sessions_expires ON platform_sessions(expires_at)`,
		`CREATE INDEX IF NOT EXISTS idx_platform_audit_created ON platform_audit(created_at)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("platform migration failed: %w", err)
		}
	}
	return nil
}

// CountPlatformAdmins returns how many platform admins exist.
func (db *DB) CountPlatformAdmins() (int, error) {
	var count int
	err := db.QueryRow(`SELECT COUNT(*) FROM platform_admins`).Scan(&count)
	return count, err
}

// BootPlatformAdmin creates the very first platform admin when the table is
// empty. It returns (false, nil) when admins already exist (no boot).
func (db *DB) BootPlatformAdmin(username, password string) (bool, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return false, errors.New("platform admin username and password are required")
	}
	if err := ValidatePasswordStrength(password); err != nil {
		return false, err
	}
	count, err := db.CountPlatformAdmins()
	if err != nil {
		return false, err
	}
	if count > 0 {
		return false, nil
	}
	hash, salt, err := HashPassword(password)
	if err != nil {
		return false, err
	}
	admin := &PlatformAdmin{
		ID:           uuid.New().String(),
		Username:     username,
		PasswordHash: hash,
		Salt:         salt,
		Active:       true,
		CreatedAt:    now(),
	}
	_, err = db.Exec(
		`INSERT INTO platform_admins (id, username, password_hash, salt, active, created_at) VALUES (?, ?, ?, ?, 1, ?)`,
		admin.ID, admin.Username, admin.PasswordHash, admin.Salt, admin.CreatedAt,
	)
	if err != nil {
		return false, err
	}
	return true, nil
}

// GetPlatformAdminByUsername loads a platform admin by username.
func (db *DB) GetPlatformAdminByUsername(username string) (*PlatformAdmin, error) {
	admin := &PlatformAdmin{}
	var active int
	err := db.QueryRow(
		`SELECT id, username, password_hash, salt, active, created_at, last_login_at FROM platform_admins WHERE username = ?`,
		strings.TrimSpace(username),
	).Scan(&admin.ID, &admin.Username, &admin.PasswordHash, &admin.Salt, &active, &admin.CreatedAt, &admin.LastLoginAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("platform admin not found")
	}
	if err != nil {
		return nil, err
	}
	admin.Active = active == 1
	return admin, nil
}

// GetPlatformAdminByID loads a platform admin by id.
func (db *DB) GetPlatformAdminByID(id string) (*PlatformAdmin, error) {
	admin := &PlatformAdmin{}
	var active int
	err := db.QueryRow(
		`SELECT id, username, password_hash, salt, active, created_at, last_login_at FROM platform_admins WHERE id = ?`,
		id,
	).Scan(&admin.ID, &admin.Username, &admin.PasswordHash, &admin.Salt, &active, &admin.CreatedAt, &admin.LastLoginAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("platform admin not found")
	}
	if err != nil {
		return nil, err
	}
	admin.Active = active == 1
	return admin, nil
}

// TouchPlatformLastLogin stamps last_login_at for an admin.
func (db *DB) TouchPlatformLastLogin(adminID string) error {
	_, err := db.Exec(`UPDATE platform_admins SET last_login_at = ? WHERE id = ?`, now(), adminID)
	return err
}

// CreatePlatformSession creates a new platform session.
func (db *DB) CreatePlatformSession(admin *PlatformAdmin) (*PlatformSession, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, err
	}
	token := hex.EncodeToString(tokenBytes)
	created := now()
	session := &PlatformSession{
		Token:     token,
		AdminID:   admin.ID,
		CreatedAt: created,
		ExpiresAt: created.Add(sessionTTL),
	}
	_, err := db.Exec(
		`INSERT INTO platform_sessions (token, admin_id, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		session.Token, session.AdminID, session.CreatedAt, session.ExpiresAt,
	)
	if err != nil {
		return nil, err
	}
	return session, nil
}

// GetPlatformSession returns the platform session for a token, or nil if not
// found/expired. It intentionally does NOT join tenant tables.
func (db *DB) GetPlatformSession(token string) (*PlatformSession, error) {
	session := &PlatformSession{}
	err := db.QueryRow(
		`SELECT token, admin_id, created_at, expires_at FROM platform_sessions WHERE token = ?`, token,
	).Scan(&session.Token, &session.AdminID, &session.CreatedAt, &session.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if now().After(session.ExpiresAt) {
		_, _ = db.Exec(`DELETE FROM platform_sessions WHERE token = ?`, token)
		return nil, nil
	}
	return session, nil
}

// DestroyPlatformSession removes a platform session.
func (db *DB) DestroyPlatformSession(token string) error {
	_, err := db.Exec(`DELETE FROM platform_sessions WHERE token = ?`, token)
	return err
}

// ListPlatformAdmins returns platform admins without sensitive fields.
func (db *DB) ListPlatformAdmins() ([]*PlatformAdmin, error) {
	rows, err := db.Query(`SELECT id, username, active, created_at, last_login_at FROM platform_admins ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*PlatformAdmin
	for rows.Next() {
		admin := &PlatformAdmin{}
		var active int
		if err := rows.Scan(&admin.ID, &admin.Username, &active, &admin.CreatedAt, &admin.LastLoginAt); err != nil {
			return nil, err
		}
		admin.Active = active == 1
		result = append(result, admin)
	}
	return result, nil
}

// RecordPlatformAudit writes one audit row for a platform write operation.
func (db *DB) RecordPlatformAudit(adminID, action, targetType, targetID, detail string) error {
	_, err := db.Exec(
		`INSERT INTO platform_audit (id, admin_id, action, target_type, target_id, detail, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		uuid.New().String(), adminID, action, targetType, targetID, detail, now(),
	)
	return err
}

// ListPlatformAuditPage returns paginated platform audit entries filtered by
// optional action and adminId.
func (db *DB) ListPlatformAuditPage(page, pageSize int, action, adminID string) ([]*PlatformAudit, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if action != "" {
		where = append(where, "action = ?")
		args = append(args, action)
	}
	if adminID != "" {
		where = append(where, "admin_id = ?")
		args = append(args, adminID)
	}
	whereClause := strings.Join(where, " AND ")
	var total int
	if err := db.QueryRow(`SELECT COUNT(*) FROM platform_audit WHERE `+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	rows, err := db.Query(
		`SELECT id, admin_id, action, target_type, target_id, detail, created_at FROM platform_audit WHERE `+whereClause+` ORDER BY created_at DESC LIMIT ? OFFSET ?`,
		append(args, pageSize, offset)...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var result []*PlatformAudit
	for rows.Next() {
		entry := &PlatformAudit{}
		if err := rows.Scan(&entry.ID, &entry.AdminID, &entry.Action, &entry.TargetType, &entry.TargetID, &entry.Detail, &entry.CreatedAt); err != nil {
			return nil, 0, err
		}
		result = append(result, entry)
	}
	return result, total, nil
}

// ListAllTenantsPage returns all tenants (no tenant_id scoping) with
// pagination and keyword/status/plan filters.
func (db *DB) ListAllTenantsPage(page, pageSize int, keyword, status, plan string) ([]*Tenant, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if keyword != "" {
		where = append(where, "name LIKE ?")
		args = append(args, "%"+keyword+"%")
	}
	if status != "" {
		where = append(where, "status = ?")
		args = append(args, status)
	}
	if plan != "" {
		where = append(where, "plan = ?")
		args = append(args, plan)
	}
	whereClause := strings.Join(where, " AND ")
	var total int
	if err := db.QueryRow(`SELECT COUNT(*) FROM tenants WHERE `+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	rows, err := db.Query(
		`SELECT id, name, plan, status, created_at, updated_at FROM tenants WHERE `+whereClause+` ORDER BY created_at DESC LIMIT ? OFFSET ?`,
		append(args, pageSize, offset)...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var result []*Tenant
	for rows.Next() {
		tenant := &Tenant{}
		if err := rows.Scan(&tenant.ID, &tenant.Name, &tenant.Plan, &tenant.Status, &tenant.CreatedAt, &tenant.UpdatedAt); err != nil {
			return nil, 0, err
		}
		result = append(result, tenant)
	}
	return result, total, nil
}

// PlatformMetrics aggregates platform-wide operational indicators.
type PlatformMetrics struct {
	TenantTotal             int            `json:"tenantTotal"`
	TenantByStatus          map[string]int `json:"tenantByStatus"`
	TenantByPlan            map[string]int `json:"tenantByPlan"`
	UserTotal               int            `json:"userTotal"`
	MRRCents                int            `json:"mrrCents"`
	RecognizedRevenueCents  int            `json:"recognizedRevenueCents"`
	PendingRevenueCents     int            `json:"pendingRevenueCents"`
	RefundedCents           int            `json:"refundedCents"`
	PaidTotalCents          int            `json:"paidTotalCents"`
	PaymentTotal            int            `json:"paymentTotal"`
}

// Metrics returns platform-wide metrics by querying across all tenants.
//
// MRR is computed only from subscriptions that are active AND whose tenant is
// active (suspended/banned/canceled tenants do not contribute) and whose
// cancel_at_period_end flag is not set. Revenue breakdown:
//   - recognizedRevenueCents: paid minus refunded (pending/failed ignored)
//   - pendingRevenueCents: sum of pending amounts
//   - refundedCents: sum of refunded amounts
func (db *DB) Metrics() (*PlatformMetrics, error) {
	metrics := &PlatformMetrics{
		TenantByStatus: map[string]int{},
		TenantByPlan:   map[string]int{},
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM tenants`).Scan(&metrics.TenantTotal); err != nil {
		return nil, err
	}
	statusRows, err := db.Query(`SELECT status, COUNT(*) FROM tenants GROUP BY status`)
	if err != nil {
		return nil, err
	}
	for statusRows.Next() {
		var status string
		var count int
		if err := statusRows.Scan(&status, &count); err != nil {
			statusRows.Close()
			return nil, err
		}
		metrics.TenantByStatus[status] = count
	}
	statusRows.Close()
	planRows, err := db.Query(`SELECT plan, COUNT(*) FROM tenants GROUP BY plan`)
	if err != nil {
		return nil, err
	}
	for planRows.Next() {
		var plan string
		var count int
		if err := planRows.Scan(&plan, &count); err != nil {
			planRows.Close()
			return nil, err
		}
		metrics.TenantByPlan[plan] = count
	}
	planRows.Close()
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&metrics.UserTotal); err != nil {
		return nil, err
	}

	// MRR: active subscriptions joined to active tenants, cancel_at_period_end=0.
	mrrRows, err := db.Query(
		`SELECT s.plan FROM subscriptions s
		 JOIN tenants t ON t.id = s.tenant_id
		 WHERE s.status = 'active' AND t.status = 'active' AND s.cancel_at_period_end = 0`,
	)
	if err != nil {
		return nil, err
	}
	for mrrRows.Next() {
		var plan string
		if err := mrrRows.Scan(&plan); err != nil {
			mrrRows.Close()
			return nil, err
		}
		if price, ok := PlanPrices[plan]; ok {
			metrics.MRRCents += price
		}
	}
	mrrRows.Close()

	// Revenue breakdown by payment status.
	for _, pair := range []struct {
		status string
		target *int
	}{
		{"paid", &metrics.PaidTotalCents},
		{"pending", &metrics.PendingRevenueCents},
		{"refunded", &metrics.RefundedCents},
	} {
		var sum int
		if err := db.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM payments WHERE status = ?`, pair.status).Scan(&sum); err != nil {
			return nil, err
		}
		*pair.target = sum
	}
	metrics.RecognizedRevenueCents = metrics.PaidTotalCents - metrics.RefundedCents
	if err := db.QueryRow(`SELECT COUNT(*) FROM payments`).Scan(&metrics.PaymentTotal); err != nil {
		return nil, err
	}
	return metrics, nil
}

// ListAuditExport returns an append-only audit stream for export. It
// supports cursor (created_at of the last seen row) and direction
// (after/before). Limit caps the page size (max 500).
func (db *DB) ListAuditExport(after, before string, limit int) ([]*PlatformAudit, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	where := []string{"1=1"}
	args := []any{}
	if after != "" {
		where = append(where, "created_at > ?")
		args = append(args, after)
	}
	if before != "" {
		where = append(where, "created_at < ?")
		args = append(args, before)
	}
	whereClause := strings.Join(where, " AND ")
	rows, err := db.Query(
		`SELECT id, admin_id, action, target_type, target_id, detail, created_at FROM platform_audit WHERE `+whereClause+` ORDER BY created_at ASC LIMIT ?`,
		append(args, limit)...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*PlatformAudit
	for rows.Next() {
		entry := &PlatformAudit{}
		if err := rows.Scan(&entry.ID, &entry.AdminID, &entry.Action, &entry.TargetType, &entry.TargetID, &entry.Detail, &entry.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, entry)
	}
	return result, nil
}

// ListAllPaymentsPage returns platform-wide payments (no tenant scoping).
func (db *DB) ListAllPaymentsPage(page, pageSize int, keyword, status, tenantID string) ([]*Payment, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if keyword != "" {
		where = append(where, "(description LIKE ? OR id LIKE ?)")
		args = append(args, "%"+keyword+"%", "%"+keyword+"%")
	}
	if status != "" {
		where = append(where, "status = ?")
		args = append(args, status)
	}
	if tenantID != "" {
		where = append(where, "tenant_id = ?")
		args = append(args, tenantID)
	}
	whereClause := strings.Join(where, " AND ")
	var total int
	if err := db.QueryRow(`SELECT COUNT(*) FROM payments WHERE `+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	rows, err := db.Query(
		`SELECT id, tenant_id, amount, currency, status, provider, COALESCE(provider_payment_id, ''), COALESCE(description, ''), created_at, paid_at FROM payments WHERE `+whereClause+` ORDER BY created_at DESC LIMIT ? OFFSET ?`,
		append(args, pageSize, offset)...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var result []*Payment
	for rows.Next() {
		payment := &Payment{}
		var providerPaymentID, description string
		if err := rows.Scan(&payment.ID, &payment.TenantID, &payment.Amount, &payment.Currency, &payment.Status, &payment.Provider, &providerPaymentID, &description, &payment.CreatedAt, &payment.PaidAt); err != nil {
			return nil, 0, err
		}
		if providerPaymentID != "" {
			payment.ProviderPaymentID = providerPaymentID
		}
		if description != "" {
			payment.Description = description
		}
		result = append(result, payment)
	}
	return result, total, nil
}
