package auth

import "testing"

func TestNewFromEnvironmentBuildsOIDCJWKSAuthenticator(t *testing.T) {
	t.Setenv("AI_KERNEL_AUTH_MODE", "oidc-jwks")
	t.Setenv("AI_KERNEL_OIDC_JWKS_URL", "https://issuer.example/keys")
	t.Setenv("AI_KERNEL_OIDC_ISSUER", "https://issuer.example")
	t.Setenv("AI_KERNEL_OIDC_AUDIENCE", "kernel-api")
	authenticator, err := NewFromEnvironment()
	if err != nil {
		t.Fatal(err)
	}
	status := authenticator.Status()
	if status.Mode != "oidc-jwks" || !status.IdentityVerified {
		t.Fatalf("OIDC authenticator status = %#v", status)
	}
}

func TestNewFromEnvironmentRejectsIncompleteOIDCJWKSConfiguration(t *testing.T) {
	t.Setenv("AI_KERNEL_AUTH_MODE", "oidc-jwks")
	if _, err := NewFromEnvironment(); err == nil {
		t.Fatal("incomplete OIDC/JWKS configuration was accepted")
	}
}
