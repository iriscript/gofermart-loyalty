package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/middleware"
	"github.com/iriscript/gofermart-loyalty/internal/services"
)

type BalanceHandler struct {
	balance *services.BalanceService
}

func NewBalanceHandler(balance *services.BalanceService) *BalanceHandler {
	return &BalanceHandler{
		balance: balance,
	}
}

func (h *BalanceHandler) GetBalance(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		c.Status(http.StatusInternalServerError)
		return
	}

	balance, err := h.balance.Get(c.Request.Context(), userID)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}

	c.JSON(http.StatusOK, balanceResponse{
		Current:   balance.Current,
		Withdrawn: balance.Withdrawn,
	})
}

func (h *BalanceHandler) Withdraw(c *gin.Context) {
	c.Status(http.StatusNotImplemented)
}

func (h *BalanceHandler) ListWithdrawals(c *gin.Context) {
	c.Status(http.StatusNotImplemented)
}
