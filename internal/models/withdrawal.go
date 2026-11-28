package models

import "time"

type Withdrawal struct {
	ID          int64
	OrderNumber string
	UserID      int64
	Sum         float64
	ProcessedAt time.Time
}
