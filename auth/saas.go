//go:build saas

package auth

import (
	"net/http"
	"strings"

	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

// SaaSTokenValidator validates SaaS auth tokens and returns tenant-scoped actor info.
type SaaSTokenValidator interface {
	ValidateToken(token string) (subject, tenantID string, roles []string, ok bool)
}

// SaaSAuthenticator authenticates requests using the SaaS user management system.
type SaaSAuthenticator struct {
	validator SaaSTokenValidator
}

// NewSaaSAuthenticator creates a SaaS authenticator.
func NewSaaSAuthenticator(validator SaaSTokenValidator) *SaaSAuthenticator {
	return &SaaSAuthenticator{validator: validator}
}

// Authenticate extracts the Bearer token and validates it against the SaaS system.
func (a *SaaSAuthenticator) Authenticate(request *http.Request) (policy.Actor, error) {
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
	return policy.Actor{Subject: subject, TenantID: tenantID, Roles: roles}, nil
}

// Status returns the authenticator status.
func (a *SaaSAuthenticator) Status() Status {
	return Status{Mode: "saas", IdentityVerified: true}
}
