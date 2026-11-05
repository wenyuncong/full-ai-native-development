package auth

import (
	"net/http"
	"strings"

	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

// TokenValidator validates a local auth token and returns the actor info.
type TokenValidator interface {
	ValidateToken(token string) (subject, tenantID string, roles []string, ok bool)
}

// LocalAuthenticator authenticates requests using local user management.
type LocalAuthenticator struct {
	validator TokenValidator
	tenantID  string
}

// NewLocalAuthenticator creates a local authenticator with the given token validator.
func NewLocalAuthenticator(validator TokenValidator, tenantID string) *LocalAuthenticator {
	return &LocalAuthenticator{validator: validator, tenantID: tenantID}
}

// Authenticate extracts the Bearer token and validates it.
func (a *LocalAuthenticator) Authenticate(request *http.Request) (policy.Actor, error) {
	const prefix = "Bearer "
	value := strings.TrimSpace(request.Header.Get("Authorization"))
	if !strings.HasPrefix(value, prefix) {
		return policy.Actor{}, ErrUnauthorized
	}
	token := strings.TrimSpace(strings.TrimPrefix(value, prefix))
	if token == "" {
		return policy.Actor{}, ErrUnauthorized
	}
	subject, tenantID, roles, ok := a.validator.ValidateToken(token)
	if !ok {
		return policy.Actor{}, ErrUnauthorized
	}
	if tenantID == "" {
		tenantID = a.tenantID
	}
	return policy.Actor{Subject: subject, TenantID: tenantID, Roles: roles}, nil
}

// Status returns the authenticator status.
func (a *LocalAuthenticator) Status() Status {
	return Status{Mode: "local", IdentityVerified: true}
}
