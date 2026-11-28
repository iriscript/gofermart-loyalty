package auth

import (
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

const MaxPasswordBytes = 72

const dummyHash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"

func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}

	return string(hash), nil
}

func CheckPassword(hash, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

func BurnPasswordComparison() {
	_ = bcrypt.CompareHashAndPassword([]byte(dummyHash), []byte("password"))
}

func PasswordTooLong(password string) bool {
	return len([]byte(password)) > MaxPasswordBytes
}
