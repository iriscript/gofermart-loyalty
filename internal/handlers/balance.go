package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/configs"
)

type BalanceHandler struct {
	cfg *configs.Configuration
}

func NewBalanceHandler(cfg *configs.Configuration) *BalanceHandler {
	return &BalanceHandler{
		cfg: cfg,
	}
}

func (h *BalanceHandler) GetBalance(c *gin.Context) {
	c.Status(http.StatusNotImplemented)
}

func (h *BalanceHandler) Withdraw(c *gin.Context) {
	c.Status(http.StatusNotImplemented)
}

func (h *BalanceHandler) ListWithdrawals(c *gin.Context) {
	c.Status(http.StatusNotImplemented)
}
