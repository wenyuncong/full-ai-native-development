//go:build saas

package saas

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"
)

const sessionTTL = 24 * time.Hour

// Session represents an authenticated user session.
type Session struct {
	Token     string    `json:"token"`
	UserID    string    `json:"userId"`
	TenantID  string    `json:"tenantId"`
	Username  string    `json:"username"`
	Role      string    `json:"role"`
	TenantName string   `json:"tenantName"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// CreateSession creates a new session for a user.
func (db *DB) CreateSession(user *User) (*Session, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, err
	}
	token := hex.EncodeToString(tokenBytes)
	now := time.Now().UTC()
	s := &Session{
		Token:     token,
		UserID:    user.ID,
		TenantID:  user.TenantID,
		Username:  user.Username,
		Role:      user.Role,
		CreatedAt: now,
		ExpiresAt: now.Add(sessionTTL),
	}
	_, err := db.Exec(
		`INSERT INTO sessions (token, user_id, tenant_id, created_at, expires_at) VALUES (?, ?, ?, ?, ?)`,
		s.Token, s.UserID, s.TenantID, s.CreatedAt, s.ExpiresAt,
	)
	if err != nil {
		return nil, err
	}
	return s, nil
}

// GetSession retrieves a session by token, returning nil if not found or expired.
func (db *DB) GetSession(token string) (*Session, error) {
	s := &Session{}
	err := db.QueryRow(
		`SELECT s.token, s.user_id, s.tenant_id, u.username, u.role, s.created_at, s.expires_at, t.name
		 FROM sessions s
		 JOIN users u ON u.id = s.user_id
		 JOIN tenants t ON t.id = s.tenant_id
		 WHERE s.token = ?`, token,
	).Scan(&s.Token, &s.UserID, &s.TenantID, &s.Username, &s.Role, &s.CreatedAt, &s.ExpiresAt, &s.TenantName)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if time.Now().UTC().After(s.ExpiresAt) {
		db.Exec(`DELETE FROM sessions WHERE token = ?`, token)
		return nil, nil
	}
	return s, nil
}

// DestroySession removes a session.
func (db *DB) DestroySession(token string) error {
	_, err := db.Exec(`DELETE FROM sessions WHERE token = ?`, token)
	return err
}

// DestroyUserSessions removes all sessions for a user.
func (db *DB) DestroyUserSessions(userID string) error {
	_, err := db.Exec(`DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

// CleanupExpiredSessions removes expired sessions.
func (db *DB) CleanupExpiredSessions() (int64, error) {
	result, err := db.Exec(`DELETE FROM sessions WHERE expires_at < ?`, time.Now().UTC())
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
