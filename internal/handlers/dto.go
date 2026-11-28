package handlers

import (
	"time"

	"github.com/iriscript/gofermart-loyalty/internal/models"
)

type credentialsRequest struct {
	Login    string `json:"login" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type tokenResponse struct {
	Token string `json:"token"`
}

type orderResponse struct {
	Number     string             `json:"number"`
	Status     models.OrderStatus `json:"status"`
	Accrual    *float64           `json:"accrual,omitempty"`
	UploadedAt time.Time          `json:"uploaded_at"`
}

type balanceResponse struct {
	Current   float64 `json:"current"`
	Withdrawn float64 `json:"withdrawn"`
}

type withdrawRequest struct {
	Order string   `json:"order" binding:"required"`
	Sum   *float64 `json:"sum" binding:"required"`
}

type withdrawalResponse struct {
	Order       string    `json:"order"`
	Sum         float64   `json:"sum"`
	ProcessedAt time.Time `json:"processed_at"`
}
