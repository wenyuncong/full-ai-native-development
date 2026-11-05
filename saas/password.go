//go:build saas

package saas

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"unicode"
)

const passwordIterations = 10000

// ValidatePasswordStrength enforces the platform-wide password policy:
//   - length >= 10
//   - at least one lowercase letter, one uppercase letter, one digit,
//     one non-alphanumeric (special) character.
//
// Returns a readable Chinese error (suitable for 40001 validation response)
// or nil when the password passes.
func ValidatePasswordStrength(password string) error {
	if len(password) < 10 {
		return errors.New("密码长度至少 10 位")
	}
	var hasLower, hasUpper, hasDigit, hasSpecial bool
	for _, r := range password {
		switch {
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsDigit(r):
			hasDigit = true
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			hasSpecial = true
		}
	}
	if !hasLower {
		return errors.New("密码必须包含至少一个小写字母")
	}
	if !hasUpper {
		return errors.New("密码必须包含至少一个大写字母")
	}
	if !hasDigit {
		return errors.New("密码必须包含至少一个数字")
	}
	if !hasSpecial {
		return errors.New("密码必须包含至少一个特殊符号")
	}
	return nil
}

// HashPassword hashes a password with a random salt using multi-round SHA-256.
func HashPassword(password string) (hashHex, saltHex string, err error) {
	salt := make([]byte, 16)
	if _, err = rand.Read(salt); err != nil {
		return
	}
	hash := hashWithSalt(password, salt)
	return hex.EncodeToString(hash), hex.EncodeToString(salt), nil
}

// VerifyPassword checks a password against stored hash and salt.
func VerifyPassword(password, hashHex, saltHex string) bool {
	salt, err := hex.DecodeString(saltHex)
	if err != nil {
		return false
	}
	candidate := hex.EncodeToString(hashWithSalt(password, salt))
	return candidate == hashHex
}

func hashWithSalt(password string, salt []byte) []byte {
	h := sha256.New()
	h.Write(salt)
	h.Write([]byte(password))
	hash := h.Sum(nil)
	for i := 0; i < passwordIterations; i++ {
		h = sha256.New()
		h.Write(hash)
		h.Write(salt)
		h.Write([]byte(password))
		hash = h.Sum(nil)
	}
	return hash
}
