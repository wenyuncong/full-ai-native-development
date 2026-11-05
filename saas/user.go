//go:build saas

package saas

import (
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

// User roles.
const (
	RoleAdmin    = "admin"
	RoleOperator = "operator"
	RoleViewer   = "viewer"
)

// User represents a tenant-scoped user.
type User struct {
	ID           string     `json:"id"`
	TenantID     string     `json:"tenantId"`
	Username     string     `json:"username"`
	PasswordHash string     `json:"-"`
	Salt         string     `json:"-"`
	Role         string     `json:"role"`
	Active       bool       `json:"active"`
	CreatedAt    time.Time  `json:"createdAt"`
	LastLoginAt  *time.Time `json:"lastLoginAt,omitempty"`
}

// PublicUser returns user info without credentials.
func (u *User) PublicUser() map[string]any {
	return map[string]any{
		"id":          u.ID,
		"tenantId":    u.TenantID,
		"username":    u.Username,
		"role":        u.Role,
		"active":      u.Active,
		"createdAt":   u.CreatedAt,
		"lastLoginAt": u.LastLoginAt,
	}
}

// CreateUser creates a new user within a tenant. The first user in a tenant becomes admin.
func (db *DB) CreateUser(tenantID, username, password, role string) (*User, error) {
	if len(username) < 3 {
		return nil, errors.New("username must be at least 3 characters")
	}
	if err := ValidatePasswordStrength(password); err != nil {
		return nil, err
	}

	// First user in tenant becomes admin
	count, err := db.CountUsers(tenantID)
	if err != nil {
		return nil, err
	}
	if count == 0 {
		role = RoleAdmin
	} else if role == "" {
		role = RoleOperator
	}

	hash, salt, err := HashPassword(password)
	if err != nil {
		return nil, err
	}

	u := &User{
		ID:           uuid.New().String(),
		TenantID:     tenantID,
		Username:     username,
		PasswordHash: hash,
		Salt:         salt,
		Role:         role,
		Active:       true,
		CreatedAt:    now(),
	}
	_, err = db.Exec(
		`INSERT INTO users (id, tenant_id, username, password_hash, salt, role, active, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		u.ID, u.TenantID, u.Username, u.PasswordHash, u.Salt, u.Role, true, u.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return u, nil
}

// GetUserByUsername retrieves a user by tenant + username.
func (db *DB) GetUserByUsername(tenantID, username string) (*User, error) {
	u := &User{}
	var lastLogin sql.NullTime
	err := db.QueryRow(
		`SELECT id, tenant_id, username, password_hash, salt, role, active, created_at, last_login_at FROM users WHERE tenant_id = ? AND username = ?`,
		tenantID, username,
	).Scan(&u.ID, &u.TenantID, &u.Username, &u.PasswordHash, &u.Salt, &u.Role, &u.Active, &u.CreatedAt, &lastLogin)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("user not found")
	}
	if lastLogin.Valid {
		t := lastLogin.Time
		u.LastLoginAt = &t
	}
	return u, err
}

// GetUserByID retrieves a user by ID.
func (db *DB) GetUserByID(id string) (*User, error) {
	u := &User{}
	var lastLogin sql.NullTime
	err := db.QueryRow(
		`SELECT id, tenant_id, username, password_hash, salt, role, active, created_at, last_login_at FROM users WHERE id = ?`, id,
	).Scan(&u.ID, &u.TenantID, &u.Username, &u.PasswordHash, &u.Salt, &u.Role, &u.Active, &u.CreatedAt, &lastLogin)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("user not found")
	}
	if lastLogin.Valid {
		t := lastLogin.Time
		u.LastLoginAt = &t
	}
	return u, err
}

// ListUsers returns all users in a tenant.
func (db *DB) ListUsers(tenantID string) ([]*User, error) {
	rows, err := db.Query(
		`SELECT id, tenant_id, username, password_hash, salt, role, active, created_at, last_login_at FROM users WHERE tenant_id = ? ORDER BY created_at`,
		tenantID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*User
	for rows.Next() {
		u := &User{}
		var lastLogin sql.NullTime
		if err := rows.Scan(&u.ID, &u.TenantID, &u.Username, &u.PasswordHash, &u.Salt, &u.Role, &u.Active, &u.CreatedAt, &lastLogin); err != nil {
			return nil, err
		}
		if lastLogin.Valid {
			t := lastLogin.Time
			u.LastLoginAt = &t
		}
		result = append(result, u)
	}
	return result, nil
}

// ListUsersPage returns a page of users in a tenant with optional keyword
// (username LIKE) and role filters, plus the total matching count.
func (db *DB) ListUsersPage(tenantID string, page, pageSize int, keyword, role string) ([]*User, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	where := "WHERE tenant_id = ?"
	args := []any{tenantID}
	if keyword != "" {
		where += " AND username LIKE ?"
		args = append(args, "%"+keyword+"%")
	}
	if role != "" {
		where += " AND role = ?"
		args = append(args, role)
	}
	var total int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	queryArgs := append(append([]any{}, args...), pageSize, offset)
	rows, err := db.Query(
		`SELECT id, tenant_id, username, password_hash, salt, role, active, created_at, last_login_at FROM users `+where+` ORDER BY created_at LIMIT ? OFFSET ?`,
		queryArgs...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var result []*User
	for rows.Next() {
		u := &User{}
		var lastLogin sql.NullTime
		if err := rows.Scan(&u.ID, &u.TenantID, &u.Username, &u.PasswordHash, &u.Salt, &u.Role, &u.Active, &u.CreatedAt, &lastLogin); err != nil {
			return nil, 0, err
		}
		if lastLogin.Valid {
			t := lastLogin.Time
			u.LastLoginAt = &t
		}
		result = append(result, u)
	}
	return result, total, nil
}

// CountUsers returns the number of users in a tenant.
func (db *DB) CountUsers(tenantID string) (int, error) {
	var count int
	err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE tenant_id = ?`, tenantID).Scan(&count)
	return count, err
}

// UpdateUserRole updates a user's role.
func (db *DB) UpdateUserRole(id, role string) error {
	_, err := db.Exec(`UPDATE users SET role = ? WHERE id = ?`, role, id)
	return err
}

// UpdateUserActive enables or disables a user.
func (db *DB) UpdateUserActive(id string, active bool) error {
	_, err := db.Exec(`UPDATE users SET active = ? WHERE id = ?`, active, id)
	if err != nil {
		return err
	}
	if !active {
		_, err = db.Exec(`DELETE FROM sessions WHERE user_id = ?`, id)
	}
	return err
}

// UpdateUserPassword updates a user's password and invalidates sessions.
func (db *DB) UpdateUserPassword(id, newPassword string) error {
	if err := ValidatePasswordStrength(newPassword); err != nil {
		return err
	}
	hash, salt, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	_, err = db.Exec(`UPDATE users SET password_hash = ?, salt = ? WHERE id = ?`, hash, salt, id)
	if err != nil {
		return err
	}
	_, err = db.Exec(`DELETE FROM sessions WHERE user_id = ?`, id)
	return err
}

// DeleteUser deletes a user.
func (db *DB) DeleteUser(id string) error {
	_, err := db.Exec(`DELETE FROM users WHERE id = ?`, id)
	return err
}

// UpdateLastLogin updates a user's last login time.
func (db *DB) UpdateLastLogin(id string) error {
	_, err := db.Exec(`UPDATE users SET last_login_at = ? WHERE id = ?`, now(), id)
	return err
}
