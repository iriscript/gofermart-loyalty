package models

import (
	"time"

	"github.com/iriscript/gofermart-loyalty/internal/points"
)

// Withdrawal is a single spending of loyalty points on an order.
type Withdrawal struct {
	ID          int64
	OrderNumber string
	UserID      int64
	Sum         points.Points
	ProcessedAt time.Time
}
