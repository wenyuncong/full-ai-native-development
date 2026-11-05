package auth

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

const defaultJWKSCacheTTL = 5 * time.Minute

type OIDCJWKSConfig struct {
	JWKSURL     string
	Issuer      string
	Audience    string
	TenantClaim string
	RolesClaim  string
	HTTPClient  *http.Client
	Now         func() time.Time
}

type OIDCJWKSAuthenticator struct {
	jwksURL     string
	issuer      string
	audience    string
	tenantClaim string
	rolesClaim  string
	client      *http.Client
	now         func() time.Time

	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time
}

func NewOIDCJWKSAuthenticator(config OIDCJWKSConfig) (*OIDCJWKSAuthenticator, error) {
	if strings.TrimSpace(config.JWKSURL) == "" || strings.TrimSpace(config.Issuer) == "" ||
		strings.TrimSpace(config.Audience) == "" {
		return nil, errors.New("oidc-jwks auth requires AI_KERNEL_OIDC_JWKS_URL, AI_KERNEL_OIDC_ISSUER, and AI_KERNEL_OIDC_AUDIENCE")
	}
	if config.TenantClaim == "" {
		config.TenantClaim = "tenant_id"
	}
	if config.RolesClaim == "" {
		config.RolesClaim = "roles"
	}
	if config.HTTPClient == nil {
		config.HTTPClient = &http.Client{Timeout: 5 * time.Second}
	}
	if config.Now == nil {
		config.Now = time.Now
	}
	return &OIDCJWKSAuthenticator{
		jwksURL: config.JWKSURL, issuer: config.Issuer, audience: config.Audience,
		tenantClaim: config.TenantClaim, rolesClaim: config.RolesClaim,
		client: config.HTTPClient, now: config.Now, keys: make(map[string]*rsa.PublicKey),
	}, nil
}

func (a *OIDCJWKSAuthenticator) Authenticate(request *http.Request) (policy.Actor, error) {
	token, ok := bearerToken(request)
	if !ok {
		return policy.Actor{}, ErrUnauthorized
	}
	header, claims, signed, signature, err := decodeJWT(token)
	if err != nil || header.Alg != "RS256" || strings.TrimSpace(header.KID) == "" {
		return policy.Actor{}, ErrUnauthorized
	}
	key, err := a.key(header.KID)
	digest := sha256.Sum256([]byte(signed))
	if err != nil || rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], signature) != nil {
		return policy.Actor{}, ErrUnauthorized
	}
	now := a.now().UTC()
	if !validStringClaim(claims, "iss", a.issuer) || !validAudience(claims["aud"], a.audience) ||
		!validTimestamp(claims["exp"], now, false) || !validTimestamp(claims["nbf"], now, true) {
		return policy.Actor{}, ErrUnauthorized
	}
	subject, subjectOK := claims["sub"].(string)
	tenantID, tenantOK := claims[a.tenantClaim].(string)
	roles, rolesOK := roleClaims(claims[a.rolesClaim])
	if !subjectOK || strings.TrimSpace(subject) == "" || !tenantOK || strings.TrimSpace(tenantID) == "" || !rolesOK || len(roles) == 0 {
		return policy.Actor{}, ErrUnauthorized
	}
	return policy.Actor{Subject: subject, TenantID: tenantID, Roles: roles}, nil
}

func (a *OIDCJWKSAuthenticator) Status() Status {
	return Status{Mode: "oidc-jwks", IdentityVerified: true}
}

func (a *OIDCJWKSAuthenticator) key(kid string) (*rsa.PublicKey, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now().UTC()
	if key, found := a.keys[kid]; found && now.Sub(a.fetchedAt) < defaultJWKSCacheTTL {
		return key, nil
	}
	if err := a.refreshLocked(); err != nil {
		return nil, err
	}
	key, found := a.keys[kid]
	if !found {
		return nil, errors.New("JWT key ID is not available")
	}
	return key, nil
}

func (a *OIDCJWKSAuthenticator) refreshLocked() error {
	request, err := http.NewRequest(http.MethodGet, a.jwksURL, nil)
	if err != nil {
		return err
	}
	response, err := a.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("JWKS endpoint returned %s", response.Status)
	}
	var document struct {
		Keys []struct {
			KID string `json:"kid"`
			KTY string `json:"kty"`
			Use string `json:"use"`
			ALG string `json:"alg"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(response.Body).Decode(&document); err != nil {
		return err
	}
	keys := make(map[string]*rsa.PublicKey)
	for _, item := range document.Keys {
		if item.KTY != "RSA" || (item.Use != "" && item.Use != "sig") || (item.ALG != "" && item.ALG != "RS256") ||
			strings.TrimSpace(item.KID) == "" {
			continue
		}
		key, err := rsaJWK(item.N, item.E)
		if err != nil {
			continue
		}
		keys[item.KID] = key
	}
	if len(keys) == 0 {
		return errors.New("JWKS has no usable RS256 signing keys")
	}
	a.keys, a.fetchedAt = keys, a.now().UTC()
	return nil
}

type jwtHeader struct {
	Alg string `json:"alg"`
	KID string `json:"kid"`
}

func decodeJWT(token string) (jwtHeader, map[string]any, string, []byte, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return jwtHeader{}, nil, "", nil, errors.New("JWT has invalid segment count")
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return jwtHeader{}, nil, "", nil, err
	}
	claimBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return jwtHeader{}, nil, "", nil, err
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return jwtHeader{}, nil, "", nil, err
	}
	var header jwtHeader
	var claims map[string]any
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return jwtHeader{}, nil, "", nil, err
	}
	if err := json.Unmarshal(claimBytes, &claims); err != nil {
		return jwtHeader{}, nil, "", nil, err
	}
	return header, claims, parts[0] + "." + parts[1], signature, nil
}

func rsaJWK(modulus, exponent string) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(modulus)
	if err != nil {
		return nil, err
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(exponent)
	if err != nil || len(eBytes) == 0 || len(eBytes) > 4 {
		return nil, errors.New("RSA JWK exponent is invalid")
	}
	exponentValue := 0
	for _, value := range eBytes {
		exponentValue = exponentValue<<8 | int(value)
	}
	if exponentValue < 3 || exponentValue%2 == 0 {
		return nil, errors.New("RSA JWK exponent is invalid")
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: exponentValue}, nil
}

func bearerToken(request *http.Request) (string, bool) {
	const prefix = "Bearer "
	value := strings.TrimSpace(request.Header.Get("Authorization"))
	if !strings.HasPrefix(value, prefix) {
		return "", false
	}
	token := strings.TrimSpace(strings.TrimPrefix(value, prefix))
	return token, token != ""
}

func validStringClaim(claims map[string]any, name, expected string) bool {
	value, ok := claims[name].(string)
	return ok && value == expected
}

func validAudience(value any, expected string) bool {
	switch typed := value.(type) {
	case string:
		return typed == expected
	case []any:
		for _, item := range typed {
			if item == expected {
				return true
			}
		}
	}
	return false
}

func validTimestamp(value any, now time.Time, notBefore bool) bool {
	if value == nil && notBefore {
		return true
	}
	number, ok := value.(float64)
	if !ok {
		return false
	}
	at := time.Unix(int64(number), 0)
	if notBefore {
		return !at.After(now)
	}
	return at.After(now)
}

func roleClaims(value any) ([]string, bool) {
	items, ok := value.([]any)
	if !ok {
		return nil, false
	}
	roles := make([]string, 0, len(items))
	for _, item := range items {
		role, ok := item.(string)
		if !ok || strings.TrimSpace(role) == "" {
			return nil, false
		}
		roles = append(roles, role)
	}
	return roles, true
}
