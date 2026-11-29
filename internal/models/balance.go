// Package models holds the domain entities of the loyalty service.
package models

// Balance is a user's loyalty point balance.
type Balance struct {
	Current   float64
	Withdrawn float64
}
