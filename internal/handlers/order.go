package handlers

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/middleware"
	"github.com/iriscript/gofermart-loyalty/internal/services"
)

const maxOrderNumberBytes = 1 << 10

// OrderHandler serves order upload and listing.
type OrderHandler struct {
	orders *services.OrderService
}

// NewOrderHandler returns an OrderHandler backed by orders.
func NewOrderHandler(orders *services.OrderService) *OrderHandler {
	return &OrderHandler{
		orders: orders,
	}
}

// CreateOrder handles POST /api/user/orders, taking the order number as a plain-text body.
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

// ListOrders handles GET /api/user/orders and answers 204 when the user has no orders.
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
