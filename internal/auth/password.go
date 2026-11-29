package auth

import (
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// MaxPasswordBytes is the longest password bcrypt accepts.
const MaxPasswordBytes = 72

const dummyHash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"

// HashPassword returns a bcrypt hash of password.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}

	return string(hash), nil
}

// CheckPassword returns nil when password matches hash.
func CheckPassword(hash, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

// BurnPasswordComparison spends the cost of a bcrypt comparison to keep login timing constant for unknown users.
func BurnPasswordComparison() {
	_ = bcrypt.CompareHashAndPassword([]byte(dummyHash), []byte("password"))
}

// PasswordTooLong reports whether password exceeds MaxPasswordBytes.
func PasswordTooLong(password string) bool {
	return len([]byte(password)) > MaxPasswordBytes
}
