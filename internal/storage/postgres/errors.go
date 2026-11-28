package postgres

import "errors"

var (
	ErrLoginTaken   = errors.New("login already taken")
	ErrUserNotFound = errors.New("user not found")

	ErrOrderAlreadyUploaded = errors.New("order already uploaded by this user")
	ErrOrderOwnedByAnother  = errors.New("order already uploaded by another user")

	ErrInsufficientFunds           = errors.New("insufficient funds")
	ErrWithdrawalAlreadyRegistered = errors.New("withdrawal for this order is already registered")
)
