package handlers

import (
	"time"

	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/points"
)

type credentialsRequest struct {
	Login    string `json:"login" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type orderResponse struct {
	Number     string             `json:"number"`
	Status     models.OrderStatus `json:"status"`
	Accrual    *points.Points     `json:"accrual,omitempty"`
	UploadedAt time.Time          `json:"uploaded_at"`
}

type balanceResponse struct {
	Current   points.Points `json:"current"`
	Withdrawn points.Points `json:"withdrawn"`
}

type withdrawRequest struct {
	Order string         `json:"order" binding:"required"`
	Sum   *points.Points `json:"sum" binding:"required"`
}

type withdrawalResponse struct {
	Order       string        `json:"order"`
	Sum         points.Points `json:"sum"`
	ProcessedAt time.Time     `json:"processed_at"`
}
