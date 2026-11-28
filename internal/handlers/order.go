package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/configs"
)

type OrderHandler struct {
	cfg *configs.Configuration
}

func NewOrderHandler(cfg *configs.Configuration) *OrderHandler {
	return &OrderHandler{
		cfg: cfg,
	}
}

func (h *OrderHandler) CreateOrder(c *gin.Context) {
	c.Status(http.StatusNotImplemented)
}

func (h *OrderHandler) ListOrders(c *gin.Context) {
	c.Status(http.StatusNotImplemented)
}
