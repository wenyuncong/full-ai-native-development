// Package secrets provides namespace-scoped secret storage with strict
// cross-namespace isolation (T3-4). A secret is only readable by code that
// holds the exact namespace it was written to; there is no "all" accessor.
package secrets

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

var (
	// ErrForbidden is returned when a caller reads or writes a namespace it
	// is not authorized for.
	ErrForbidden = errors.New("secret access forbidden for namespace")
	// ErrNotFound is returned when a secret key does not exist in the
	// requested namespace.
	ErrNotFound = errors.New("secret not found")
)

// Store is an in-memory namespace-scoped secret store with principal-based
// namespace authorization. It is the default implementation; swap via the
// versioned adapter registry (adapters package).
type Store struct {
	mu       sync.RWMutex
	secrets  map[string]map[string]string // namespace -> key -> value
	access   map[string]map[string]bool   // subject -> namespace -> allowed
	auditLog []AuditEntry
}

// AuditEntry records every access for the audit chain.
type AuditEntry struct {
	Namespace string `json:"namespace"`
	Key       string `json:"key"`
	Action    string `json:"action"` // get|set|delete|grant
	Subject   string `json:"subject"`
}

// New creates an empty Store. Nothing is readable until Grant is called.
func New() *Store {
	return &Store{secrets: map[string]map[string]string{}, access: map[string]map[string]bool{}}
}

// Grant authorizes a subject to access one namespace. Granting a namespace to
// a subject does not grant any other namespace (no wildcard propagation).
func (store *Store) Grant(subject, namespace string) error {
	subject = strings.TrimSpace(subject)
	namespace, _ = validate(namespace, "")
	if subject == "" {
		return errors.New("subject is required")
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.access[subject] == nil {
		store.access[subject] = map[string]bool{}
	}
	store.access[subject][namespace] = true
	store.auditLog = append(store.auditLog, AuditEntry{Namespace: namespace, Key: "*", Action: "grant", Subject: subject})
	return nil
}

func (store *Store) authorized(subject, namespace string) bool {
	subject = strings.TrimSpace(subject)
	return subject != "" && store.access[subject][namespace]
}

// Set writes a secret into namespace. The subject must be authorized for the
// namespace; a different namespace can never be addressed without its own
// grant.
func (store *Store) Set(namespace, key, value, subject string) error {
	namespace, key = validate(namespace, key)
	store.mu.Lock()
	defer store.mu.Unlock()
	if !store.authorized(subject, namespace) {
		return fmt.Errorf("%w: %s", ErrForbidden, namespace)
	}
	if store.secrets[namespace] == nil {
		store.secrets[namespace] = map[string]string{}
	}
	store.secrets[namespace][key] = value
	store.auditLog = append(store.auditLog, AuditEntry{Namespace: namespace, Key: key, Action: "set", Subject: subject})
	return nil
}

// Get reads a secret from exactly one namespace. The subject must be granted
// that namespace; cross-namespace reads are denied even if the caller knows
// the other namespace name.
func (store *Store) Get(namespace, key, subject string) (string, error) {
	namespace, key = validate(namespace, key)
	store.mu.RLock()
	defer store.mu.RUnlock()
	if !store.authorized(subject, namespace) {
		return "", fmt.Errorf("%w: %s", ErrForbidden, namespace)
	}
	value, found := store.secrets[namespace][key]
	if !found {
		return "", fmt.Errorf("%w: %s/%s", ErrNotFound, namespace, key)
	}
	store.auditLog = append(store.auditLog, AuditEntry{Namespace: namespace, Key: key, Action: "get", Subject: subject})
	return value, nil
}

// Delete removes a secret from a namespace, subject to the same grant.
func (store *Store) Delete(namespace, key, subject string) error {
	namespace, key = validate(namespace, key)
	store.mu.Lock()
	defer store.mu.Unlock()
	if !store.authorized(subject, namespace) {
		return fmt.Errorf("%w: %s", ErrForbidden, namespace)
	}
	if _, found := store.secrets[namespace][key]; !found {
		return fmt.Errorf("%w: %s/%s", ErrNotFound, namespace, key)
	}
	delete(store.secrets[namespace], key)
	store.auditLog = append(store.auditLog, AuditEntry{Namespace: namespace, Key: key, Action: "delete", Subject: subject})
	return nil
}

// NamespaceKeys lists the keys visible inside one namespace for an authorized
// subject.
func (store *Store) NamespaceKeys(namespace, subject string) ([]string, error) {
	namespace, _ = validate(namespace, "")
	store.mu.RLock()
	defer store.mu.RUnlock()
	if !store.authorized(subject, namespace) {
		return nil, fmt.Errorf("%w: %s", ErrForbidden, namespace)
	}
	keys := make([]string, 0, len(store.secrets[namespace]))
	for key := range store.secrets[namespace] {
		keys = append(keys, key)
	}
	return keys, nil
}

// Audit returns a copy of the access audit log.
func (store *Store) Audit() []AuditEntry {
	store.mu.RLock()
	defer store.mu.RUnlock()
	result := make([]AuditEntry, len(store.auditLog))
	copy(result, store.auditLog)
	return result
}

func validate(namespace, key string) (string, string) {
	namespace = strings.TrimSpace(namespace)
	key = strings.TrimSpace(key)
	if namespace == "" {
		namespace = "default"
	}
	if key == "" {
		key = "default"
	}
	return namespace, key
}
