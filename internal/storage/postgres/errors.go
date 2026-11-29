// Package postgres implements the storage layer of the loyalty service on PostgreSQL.
package postgres

import "errors"

var (
	// ErrLoginTaken means the login violates the unique constraint on users.
	ErrLoginTaken = errors.New("login already taken")
	// ErrUserNotFound means no user row matches the requested login.
	ErrUserNotFound = errors.New("user not found")

	// ErrOrderAlreadyUploaded means the stored order already belongs to the same user.
	ErrOrderAlreadyUploaded = errors.New("order already uploaded by this user")
	// ErrOrderOwnedByAnother means the stored order belongs to a different user.
	ErrOrderOwnedByAnother = errors.New("order already uploaded by another user")

	// ErrInsufficientFunds means the computed balance does not cover the withdrawal.
	ErrInsufficientFunds = errors.New("insufficient funds")
	// ErrWithdrawalAlreadyRegistered means a withdrawal row for this order number already exists.
	ErrWithdrawalAlreadyRegistered = errors.New("withdrawal for this order is already registered")
)
