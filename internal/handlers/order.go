package handlers

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/middleware"
	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/services"
)

const maxOrderNumberBytes = 1 << 10

type orderResponse struct {
	Number     string             `json:"number"`
	Status     models.OrderStatus `json:"status"`
	Accrual    *float64           `json:"accrual,omitempty"`
	UploadedAt time.Time          `json:"uploaded_at"`
}

type OrderHandler struct {
	orders *services.OrderService
}

func NewOrderHandler(orders *services.OrderService) *OrderHandler {
	return &OrderHandler{
		orders: orders,
	}
}

func (h *OrderHandler) CreateOrder(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		c.Status(http.StatusInternalServerError)
		return
	}

	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxOrderNumberBytes))
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}

	number := strings.TrimSpace(string(body))
	if number == "" {
		c.Status(http.StatusBadRequest)
		return
	}

	err = h.orders.Create(c.Request.Context(), userID, number)
	switch {
	case err == nil:
		c.Status(http.StatusAccepted)
	case errors.Is(err, services.ErrInvalidOrderNumber):
		c.Status(http.StatusUnprocessableEntity)
	case errors.Is(err, services.ErrOrderAlreadyUploaded):
		c.Status(http.StatusOK)
	case errors.Is(err, services.ErrOrderOwnedByAnother):
		c.Status(http.StatusConflict)
	default:
		c.Status(http.StatusInternalServerError)
	}
}

func (h *OrderHandler) ListOrders(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		c.Status(http.StatusInternalServerError)
		return
	}

	orders, err := h.orders.List(c.Request.Context(), userID)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if len(orders) == 0 {
		c.Status(http.StatusNoContent)
		return
	}

	response := make([]orderResponse, 0, len(orders))
	for _, order := range orders {
		response = append(response, orderResponse{
			Number:     order.Number,
			Status:     order.Status,
			Accrual:    order.Accrual,
			UploadedAt: order.UploadedAt,
		})
	}

	c.JSON(http.StatusOK, response)
}
