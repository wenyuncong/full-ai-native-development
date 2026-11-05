// Package usermgmt provides local user management: registration, login,
// password change, role-based access control, and user CRUD.
// The first registered user automatically becomes admin.
package usermgmt

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Role constants.
const (
	RoleAdmin    = "admin"
	RoleOperator = "operator"
	RoleViewer   = "viewer"
)

// ValidRoles lists all supported roles.
var ValidRoles = []string{RoleAdmin, RoleOperator, RoleViewer}

// User represents a local user account.
type User struct {
	ID          string     `json:"id"`
	Username    string     `json:"username"`
	PasswordHash string    `json:"passwordHash"`
	Salt        string     `json:"salt"`
	Role        string     `json:"role"`
	CreatedAt   time.Time  `json:"createdAt"`
	LastLoginAt *time.Time `json:"lastLoginAt,omitempty"`
	Active      bool       `json:"active"`
}

// PublicUser returns user info without password hash/salt.
func (u *User) PublicUser() map[string]any {
	return map[string]any{
		"id":          u.ID,
		"username":    u.Username,
		"role":        u.Role,
		"createdAt":   u.CreatedAt,
		"lastLoginAt": u.LastLoginAt,
		"active":      u.Active,
	}
}

// Store persists users to a JSON file.
type Store struct {
	mu       sync.RWMutex
	path     string
	users    map[string]*User // keyed by ID
	byName   map[string]string // username -> ID
}

// NewStore creates or loads a user store at the given path.
func NewStore(path string) (*Store, error) {
	s := &Store{
		path:   path,
		users:  make(map[string]*User),
		byName: make(map[string]string),
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var users []*User
	if err := json.Unmarshal(data, &users); err != nil {
		return err
	}
	for _, u := range users {
		s.users[u.ID] = u
		s.byName[u.Username] = u.ID
	}
	return nil
}

func (s *Store) save() error {
	users := make([]*User, 0, len(s.users))
	for _, u := range s.users {
		users = append(users, u)
	}
	data, err := json.MarshalIndent(users, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o600)
}

// IsEmpty returns true if no users exist (first registration becomes admin).
func (s *Store) IsEmpty() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.users) == 0
}

// GetByUsername finds a user by username.
func (s *Store) GetByUsername(username string) (*User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.byName[username]
	if !ok {
		return nil, false
	}
	u, ok := s.users[id]
	return u, ok
}

// GetByID finds a user by ID.
func (s *Store) GetByID(id string) (*User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[id]
	return u, ok
}

// List returns all users.
func (s *Store) List() []*User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]*User, 0, len(s.users))
	for _, u := range s.users {
		result = append(result, u)
	}
	return result
}

// Create adds a new user.
func (s *Store) Create(u *User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.byName[u.Username]; exists {
		return errors.New("username already exists")
	}
	s.users[u.ID] = u
	s.byName[u.Username] = u.ID
	return s.save()
}

// Update modifies an existing user.
func (s *Store) Update(u *User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.users[u.ID]; !exists {
		return errors.New("user not found")
	}
	s.users[u.ID] = u
	return s.save()
}

// Delete removes a user by ID.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, exists := s.users[id]
	if !exists {
		return errors.New("user not found")
	}
	delete(s.users, id)
	delete(s.byName, u.Username)
	return s.save()
}

// Count returns the number of users.
func (s *Store) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.users)
}
