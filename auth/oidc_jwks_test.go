package auth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOIDCJWKSAuthenticatorVerifiesRS256Claims(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	server := jwksServer(t, &privateKey.PublicKey, "key-1")
	defer server.Close()
	now := time.Date(2026, 8, 10, 2, 0, 0, 0, time.UTC)
	authenticator, err := NewOIDCJWKSAuthenticator(OIDCJWKSConfig{
		JWKSURL: server.URL, Issuer: "https://issuer.example", Audience: "kernel-api",
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	token := signedJWT(t, privateKey, "key-1", map[string]any{
		"iss": "https://issuer.example", "aud": []string{"kernel-api"}, "sub": "developer@example.com",
		"tenant_id": "tenant-a", "roles": []string{"developer"}, "exp": now.Add(time.Minute).Unix(),
	})
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	actor, err := authenticator.Authenticate(request)
	if err != nil || actor.Subject != "developer@example.com" || actor.TenantID != "tenant-a" || len(actor.Roles) != 1 {
		t.Fatalf("authenticated actor = %#v, err = %v", actor, err)
	}
	if status := authenticator.Status(); status.Mode != "oidc-jwks" || !status.IdentityVerified {
		t.Fatalf("status = %#v", status)
	}
}

func TestOIDCJWKSAuthenticatorRejectsInvalidClaimsAndUnknownKey(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	server := jwksServer(t, &privateKey.PublicKey, "key-1")
	defer server.Close()
	now := time.Date(2026, 8, 10, 2, 0, 0, 0, time.UTC)
	authenticator, err := NewOIDCJWKSAuthenticator(OIDCJWKSConfig{
		JWKSURL: server.URL, Issuer: "https://issuer.example", Audience: "kernel-api",
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		kid    string
		claims map[string]any
	}{
		{
			name: "wrong issuer", kid: "key-1",
			claims: map[string]any{"iss": "https://other.example", "aud": "kernel-api", "sub": "user", "tenant_id": "tenant", "roles": []string{"developer"}, "exp": now.Add(time.Minute).Unix()},
		},
		{
			name: "expired", kid: "key-1",
			claims: map[string]any{"iss": "https://issuer.example", "aud": "kernel-api", "sub": "user", "tenant_id": "tenant", "roles": []string{"developer"}, "exp": now.Add(-time.Second).Unix()},
		},
		{
			name: "unknown key", kid: "missing",
			claims: map[string]any{"iss": "https://issuer.example", "aud": "kernel-api", "sub": "user", "tenant_id": "tenant", "roles": []string{"developer"}, "exp": now.Add(time.Minute).Unix()},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.Header.Set("Authorization", "Bearer "+signedJWT(t, privateKey, testCase.kid, testCase.claims))
			if _, err := authenticator.Authenticate(request); err == nil {
				t.Fatal("invalid OIDC token was accepted")
			}
		})
	}
}

func jwksServer(t *testing.T, key *rsa.PublicKey, kid string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		encoded, err := json.Marshal(map[string]any{
			"keys": []any{map[string]any{
				"kty": "RSA", "kid": kid, "use": "sig", "alg": "RS256",
				"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
				"e": base64.RawURLEncoding.EncodeToString(bigEndian(key.E)),
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write(encoded)
	}))
}

func signedJWT(t *testing.T, privateKey *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	header, err := json.Marshal(map[string]string{"alg": "RS256", "kid": kid, "typ": "JWT"})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	signed := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(signed))
	signature, err := rsa.SignPKCS1v15(rand.Reader, privateKey, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return signed + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func bigEndian(value int) []byte {
	result := make([]byte, 0, 4)
	for remaining := value; remaining > 0; remaining >>= 8 {
		result = append([]byte{byte(remaining)}, result...)
	}
	return result
}
