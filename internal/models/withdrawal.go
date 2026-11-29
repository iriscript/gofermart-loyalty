package models

import "time"

// Withdrawal is a single spending of loyalty points on an order.
type Withdrawal struct {
	ID          int64
	OrderNumber string
	UserID      int64
	Sum         float64
	ProcessedAt time.Time
}
