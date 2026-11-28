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
	c.Status(http.StatusNotImplemented)
}
