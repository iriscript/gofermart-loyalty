package models

import (
	"time"

	"github.com/iriscript/gofermart-loyalty/internal/points"
)

// OrderStatus is the processing state of an order in the accrual pipeline.
type OrderStatus string

const (
	// OrderStatusNew means the order is accepted but not sent to the accrual system yet.
	OrderStatusNew OrderStatus = "NEW"
	// OrderStatusProcessing means the accrual system is still calculating the reward.
	OrderStatusProcessing OrderStatus = "PROCESSING"
	// OrderStatusInvalid means the accrual system rejected the order number.
	OrderStatusInvalid OrderStatus = "INVALID"
	// OrderStatusProcessed means the reward is calculated and final.
	OrderStatusProcessed OrderStatus = "PROCESSED"
)

// Order is an order number uploaded by a user for accrual calculation.
type Order struct {
	ID         int64
	Number     string
	UserID     int64
	Status     OrderStatus
	Accrual    *points.Points
	UploadedAt time.Time
}
