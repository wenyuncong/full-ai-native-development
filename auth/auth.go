package auth

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

var ErrUnauthorized = errors.New("authentication is required")

type Authenticator interface {
	Authenticate(*http.Request) (policy.Actor, error)
	Status() Status
}

type Status struct {
	Mode             string `json:"mode"`
	IdentityVerified bool   `json:"identityVerified"`
}

type DevelopmentAuthenticator struct{}

func (DevelopmentAuthenticator) Authenticate(_ *http.Request) (policy.Actor, error) {
	return policy.Actor{}, nil
}

func (DevelopmentAuthenticator) Status() Status {
	return Status{Mode: "development", IdentityVerified: false}
}

type StaticBearerAuthenticator struct {
	token string
	actor policy.Actor
}

func NewFromEnvironment() (Authenticator, error) {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("AI_KERNEL_AUTH_MODE")))
	switch mode {
	case "", "development":
		return DevelopmentAuthenticator{}, nil
	case "static-bearer":
		token := strings.TrimSpace(os.Getenv("AI_KERNEL_AUTH_TOKEN"))
		subject := strings.TrimSpace(os.Getenv("AI_KERNEL_AUTH_SUBJECT"))
		tenantID := strings.TrimSpace(os.Getenv("AI_KERNEL_AUTH_TENANT_ID"))
		roles := splitCSV(os.Getenv("AI_KERNEL_AUTH_ROLES"))
		if token == "" || subject == "" || tenantID == "" || len(roles) == 0 {
			return nil, errors.New("static-bearer auth requires AI_KERNEL_AUTH_TOKEN, AI_KERNEL_AUTH_SUBJECT, AI_KERNEL_AUTH_TENANT_ID, and AI_KERNEL_AUTH_ROLES")
		}
		return StaticBearerAuthenticator{
			token: token,
			actor: policy.Actor{Subject: subject, TenantID: tenantID, Roles: roles},
		}, nil
	case "oidc-jwks":
		return NewOIDCJWKSAuthenticator(OIDCJWKSConfig{
			JWKSURL:     strings.TrimSpace(os.Getenv("AI_KERNEL_OIDC_JWKS_URL")),
			Issuer:      strings.TrimSpace(os.Getenv("AI_KERNEL_OIDC_ISSUER")),
			Audience:    strings.TrimSpace(os.Getenv("AI_KERNEL_OIDC_AUDIENCE")),
			TenantClaim: strings.TrimSpace(os.Getenv("AI_KERNEL_OIDC_TENANT_CLAIM")),
			RolesClaim:  strings.TrimSpace(os.Getenv("AI_KERNEL_OIDC_ROLES_CLAIM")),
		})
	default:
		return nil, errors.New("AI_KERNEL_AUTH_MODE must be development, static-bearer, or oidc-jwks")
	}
}

func (a StaticBearerAuthenticator) Authenticate(request *http.Request) (policy.Actor, error) {
	const prefix = "Bearer "
	value := strings.TrimSpace(request.Header.Get("Authorization"))
	if !strings.HasPrefix(value, prefix) {
		return policy.Actor{}, ErrUnauthorized
	}
	token := strings.TrimSpace(strings.TrimPrefix(value, prefix))
	if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(a.token)) != 1 {
		return policy.Actor{}, ErrUnauthorized
	}
	return a.actor, nil
}

func (StaticBearerAuthenticator) Status() Status {
	return Status{Mode: "static-bearer", IdentityVerified: true}
}

func Require(authenticator Authenticator, next http.HandlerFunc, writeError func(http.ResponseWriter, error)) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if _, err := authenticator.Authenticate(request); err != nil {
			writeError(writer, err)
			return
		}
		next(writer, request)
	}
}

func splitCSV(value string) []string {
	raw := strings.Split(value, ",")
	result := make([]string, 0, len(raw))
	for _, item := range raw {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}
