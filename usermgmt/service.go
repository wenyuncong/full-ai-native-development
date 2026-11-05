package usermgmt

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// newUUID generates a random UUID v4.
func newUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return hex.EncodeToString(b[:4]) + "-" + hex.EncodeToString(b[4:6]) + "-" +
		hex.EncodeToString(b[6:8]) + "-" + hex.EncodeToString(b[8:10]) + "-" + hex.EncodeToString(b[10:])
}

// Service provides user management business logic.
type Service struct {
	store    *Store
	sessions *SessionManager
}

// NewService creates a new user management service.
func NewService(store *Store) *Service {
	return &Service{
		store:    store,
		sessions: NewSessionManager(),
	}
}

// Sessions returns the session manager.
func (s *Service) Sessions() *SessionManager {
	return s.sessions
}

// Store returns the user store.
func (s *Service) Store() *Store {
	return s.store
}

// Register creates a new user. The first user automatically becomes admin.
// Subsequent registrations require admin role (enforced at API layer).
func (s *Service) Register(username, password, requestedRole string) (*User, error) {
	if len(username) < 3 {
		return nil, errors.New("username must be at least 3 characters")
	}
	if len(password) < 6 {
		return nil, errors.New("password must be at least 6 characters")
	}

	role := RoleOperator
	if s.store.IsEmpty() {
		role = RoleAdmin // first user is admin
	} else if requestedRole != "" {
		if !isValidRole(requestedRole) {
			return nil, fmt.Errorf("invalid role: %s", requestedRole)
		}
		role = requestedRole
	}

	hash, salt, err := HashPassword(password)
	if err != nil {
		return nil, err
	}

	user := &User{
		ID:           newUUID(),
		Username:     username,
		PasswordHash: hash,
		Salt:         salt,
		Role:         role,
		CreatedAt:    time.Now().UTC(),
		Active:       true,
	}

	if err := s.store.Create(user); err != nil {
		return nil, err
	}
	return user, nil
}

// Login authenticates a user and creates a session.
func (s *Service) Login(username, password string) (*Session, error) {
	user, ok := s.store.GetByUsername(username)
	if !ok {
		return nil, errors.New("invalid username or password")
	}
	if !user.Active {
		return nil, errors.New("account is disabled")
	}
	if !VerifyPassword(password, user.PasswordHash, user.Salt) {
		return nil, errors.New("invalid username or password")
	}

	now := time.Now().UTC()
	user.LastLoginAt = &now
	if err := s.store.Update(user); err != nil {
		return nil, err
	}

	session, err := s.sessions.Create(user)
	if err != nil {
		return nil, err
	}
	return session, nil
}

// SoftLogin creates a read-only session for a developer identifier without
// password verification (local soft-auth mode). The identity is ephemeral:
// it is not persisted as a user record. An empty subject is rejected.
func (s *Service) SoftLogin(subject string) (*Session, error) {
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return nil, errors.New("subject is required")
	}
	now := time.Now().UTC()
	user := &User{
		ID:        newUUID(),
		Username:  subject,
		Role:      RoleViewer,
		CreatedAt: now,
		Active:    true,
	}
	return s.sessions.Create(user)
}

// Logout destroys a session.
func (s *Service) Logout(token string) {
	s.sessions.Destroy(token)
}

// ChangePassword changes a user's password.
func (s *Service) ChangePassword(userID, oldPassword, newPassword string) error {
	user, ok := s.store.GetByID(userID)
	if !ok {
		return errors.New("user not found")
	}
	if !VerifyPassword(oldPassword, user.PasswordHash, user.Salt) {
		return errors.New("current password is incorrect")
	}
	if len(newPassword) < 6 {
		return errors.New("new password must be at least 6 characters")
	}

	hash, salt, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	user.PasswordHash = hash
	user.Salt = salt
	if err := s.store.Update(user); err != nil {
		return err
	}
	// Invalidate all sessions for this user (force re-login)
	s.sessions.DestroyUserSessions(userID)
	return nil
}

// AdminResetPassword resets a user's password (admin only).
func (s *Service) AdminResetPassword(userID, newPassword string) error {
	user, ok := s.store.GetByID(userID)
	if !ok {
		return errors.New("user not found")
	}
	if len(newPassword) < 6 {
		return errors.New("new password must be at least 6 characters")
	}

	hash, salt, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	user.PasswordHash = hash
	user.Salt = salt
	if err := s.store.Update(user); err != nil {
		return err
	}
	s.sessions.DestroyUserSessions(userID)
	return nil
}

// SetRole changes a user's role (admin only).
func (s *Service) SetRole(userID, role string) error {
	if !isValidRole(role) {
		return fmt.Errorf("invalid role: %s", role)
	}
	user, ok := s.store.GetByID(userID)
	if !ok {
		return errors.New("user not found")
	}
	user.Role = role
	return s.store.Update(user)
}

// SetActive enables or disables a user (admin only).
func (s *Service) SetActive(userID string, active bool) error {
	user, ok := s.store.GetByID(userID)
	if !ok {
		return errors.New("user not found")
	}
	user.Active = active
	if err := s.store.Update(user); err != nil {
		return err
	}
	if !active {
		s.sessions.DestroyUserSessions(userID)
	}
	return nil
}

// DeleteUser removes a user (admin only). Cannot delete yourself.
func (s *Service) DeleteUser(userID, currentUserID string) error {
	if userID == currentUserID {
		return errors.New("cannot delete your own account")
	}
	s.sessions.DestroyUserSessions(userID)
	return s.store.Delete(userID)
}

// ListUsers returns all users as public info.
func (s *Service) ListUsers() []map[string]any {
	users := s.store.List()
	result := make([]map[string]any, 0, len(users))
	for _, u := range users {
		result = append(result, u.PublicUser())
	}
	return result
}

// AuthenticateToken validates a token and returns the session.
func (s *Service) AuthenticateToken(token string) *Session {
	return s.sessions.Get(token)
}

// ValidateToken implements auth.TokenValidator.
func (s *Service) ValidateToken(token string) (subject, tenantID string, roles []string, ok bool) {
	session := s.sessions.Get(token)
	if session == nil {
		return "", "", nil, false
	}
	return session.Username, "", []string{session.Role}, true
}

func isValidRole(role string) bool {
	for _, r := range ValidRoles {
		if r == role {
			return true
		}
	}
	return false
}
