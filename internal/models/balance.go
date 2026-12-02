// Package models holds the domain entities of the loyalty service.
package models

import "github.com/iriscript/gofermart-loyalty/internal/points"

// Balance is a user's loyalty point balance.
type Balance struct {
	Current   points.Points
	Withdrawn points.Points
}
