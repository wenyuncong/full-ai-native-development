package usermgmt

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
)

const passwordIterations = 10000

// HashPassword hashes a password with a random salt using PBKDF2-like
// multi-round SHA-256. Returns (hashHex, saltHex).
func HashPassword(password string) (string, string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", "", err
	}
	hash := hashWithSalt(password, salt)
	return hex.EncodeToString(hash), hex.EncodeToString(salt), nil
}

// VerifyPassword checks a password against a stored hash and salt.
func VerifyPassword(password, hashHex, saltHex string) bool {
	salt, err := hex.DecodeString(saltHex)
	if err != nil {
		return false
	}
	candidate := hashWithSalt(password, salt)
	candidateHex := hex.EncodeToString(candidate)
	return candidateHex == hashHex
}

func hashWithSalt(password string, salt []byte) []byte {
	// Initial hash: SHA256(salt + password)
	h := sha256.New()
	h.Write(salt)
	h.Write([]byte(password))
	hash := h.Sum(nil)

	// Multi-round iteration
	for i := 0; i < passwordIterations; i++ {
		h = sha256.New()
		h.Write(hash)
		h.Write(salt)
		h.Write([]byte(password))
		hash = h.Sum(nil)
	}
	return hash
}
