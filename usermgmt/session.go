package usermgmt

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

const sessionTTL = 24 * time.Hour

// Session represents an active user session.
type Session struct {
	Token     string
	UserID    string
	Username  string
	Role      string
	CreatedAt time.Time
	ExpiresAt time.Time
}

// SessionManager manages active sessions in memory.
type SessionManager struct {
	mu       sync.RWMutex
	sessions map[string]*Session // token -> session
}

// NewSessionManager creates a new session manager.
func NewSessionManager() *SessionManager {
	return &SessionManager{
		sessions: make(map[string]*Session),
	}
}

// Create creates a new session for a user.
func (sm *SessionManager) Create(user *User) (*Session, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, err
	}
	token := hex.EncodeToString(tokenBytes)
	now := time.Now().UTC()
	session := &Session{
		Token:     token,
		UserID:    user.ID,
		Username:  user.Username,
		Role:      user.Role,
		CreatedAt: now,
		ExpiresAt: now.Add(sessionTTL),
	}
	sm.mu.Lock()
	sm.sessions[token] = session
	sm.mu.Unlock()
	return session, nil
}

// Get retrieves a session by token, returning nil if not found or expired.
func (sm *SessionManager) Get(token string) *Session {
	sm.mu.RLock()
	session, ok := sm.sessions[token]
	sm.mu.RUnlock()
	if !ok {
		return nil
	}
	if time.Now().UTC().After(session.ExpiresAt) {
		sm.mu.Lock()
		delete(sm.sessions, token)
		sm.mu.Unlock()
		return nil
	}
	return session
}

// Destroy removes a session.
func (sm *SessionManager) Destroy(token string) {
	sm.mu.Lock()
	delete(sm.sessions, token)
	sm.mu.Unlock()
}

// DestroyUserSessions removes all sessions for a user.
func (sm *SessionManager) DestroyUserSessions(userID string) {
	sm.mu.Lock()
	for token, session := range sm.sessions {
		if session.UserID == userID {
			delete(sm.sessions, token)
		}
	}
	sm.mu.Unlock()
}

// CleanupExpired removes expired sessions.
func (sm *SessionManager) CleanupExpired() {
	now := time.Now().UTC()
	sm.mu.Lock()
	for token, session := range sm.sessions {
		if now.After(session.ExpiresAt) {
			delete(sm.sessions, token)
		}
	}
	sm.mu.Unlock()
}
