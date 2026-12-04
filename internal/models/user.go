package models

import "time"

// User is a registered account of the loyalty service.
type User struct {
	ID           int64
	Login        string
	PasswordHash string
	CreatedAt    time.Time
}
