//go:build saas

package saas

import (
	"errors"
	"strings"
)

// Service provides high-level SaaS business logic.
type Service struct {
	db *DB
}

// NewService creates a new SaaS service.
func NewService(db *DB) *Service {
	return &Service{db: db}
}

// DB returns the underlying database.
func (s *Service) DB() *DB { return s.db }

// RegisterTenant creates a new tenant with its first admin user.
func (s *Service) RegisterTenant(tenantName, username, password string) (*Tenant, *User, error) {
	if tenantName == "" {
		return nil, nil, errors.New("tenant name is required")
	}
	tenant, err := s.db.CreateTenant(tenantName, PlanFree)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, nil, errors.New("tenant name already exists")
		}
		return nil, nil, err
	}
	user, err := s.db.CreateUser(tenant.ID, username, password, RoleAdmin)
	if err != nil {
		s.db.DeleteTenant(tenant.ID) // rollback
		return nil, nil, err
	}
	return tenant, user, nil
}

// Login authenticates a user with tenant name + username + password.
func (s *Service) Login(tenantName, username, password string) (*Session, error) {
	tenant, err := s.db.GetTenantByName(tenantName)
	if err != nil {
		return nil, errors.New("invalid tenant or credentials")
	}
	if tenant.Status != TenantActive {
		return nil, errors.New("tenant is suspended")
	}
	user, err := s.db.GetUserByUsername(tenant.ID, username)
	if err != nil {
		return nil, errors.New("invalid tenant or credentials")
	}
	if !user.Active {
		return nil, errors.New("account is disabled")
	}
	if !VerifyPassword(password, user.PasswordHash, user.Salt) {
		return nil, errors.New("invalid tenant or credentials")
	}
	s.db.UpdateLastLogin(user.ID)
	session, err := s.db.CreateSession(user)
	if err != nil {
		return nil, err
	}
	session.TenantName = tenant.Name
	return session, nil
}

// AuthenticateToken validates a token and returns the session.
func (s *Service) AuthenticateToken(token string) (*Session, error) {
	return s.db.GetSession(token)
}

// ValidateToken implements auth.TokenValidator.
func (s *Service) ValidateToken(token string) (subject, tenantID string, roles []string, ok bool) {
	session, err := s.db.GetSession(token)
	if err != nil || session == nil {
		return "", "", nil, false
	}
	return session.Username, session.TenantID, []string{session.Role}, true
}

// CheckQuota checks if a tenant has exceeded a quota and increments usage if allowed.
func (s *Service) CheckAndIncrement(tenantID, resource string, amount int) (bool, error) {
	allowed, limit, current, err := s.db.CheckQuota(tenantID, resource)
	if err != nil {
		return false, err
	}
	if !allowed {
		return false, nil
	}
	if err := s.db.IncrementUsage(tenantID, resource, amount); err != nil {
		return false, err
	}
	_ = limit
	_ = current
	return true, nil
}
