package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/middleware"
	"github.com/iriscript/gofermart-loyalty/internal/services"
)

// BalanceHandler serves balance, withdrawal and withdrawal history requests.
type BalanceHandler struct {
	balance *services.BalanceService
}

// NewBalanceHandler returns a BalanceHandler backed by balance.
func NewBalanceHandler(balance *services.BalanceService) *BalanceHandler {
	return &BalanceHandler{
		balance: balance,
	}
}

// GetBalance handles GET /api/user/balance.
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

// Withdraw handles POST /api/user/balance/withdraw.
func (h *BalanceHandler) Withdraw(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		c.Status(http.StatusInternalServerError)
		return
	}

	var req withdrawRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Status(http.StatusBadRequest)
		return
	}

	err := h.balance.Withdraw(c.Request.Context(), userID, req.Order, *req.Sum)
	switch {
	case err == nil:
		c.Status(http.StatusOK)
	case errors.Is(err, services.ErrInvalidOrderNumber),
		errors.Is(err, services.ErrInvalidWithdrawalSum),
		errors.Is(err, services.ErrWithdrawalAlreadyRegistered):
		c.Status(http.StatusUnprocessableEntity)
	case errors.Is(err, services.ErrInsufficientFunds):
		c.Status(http.StatusPaymentRequired)
	default:
		c.Status(http.StatusInternalServerError)
	}
}

// ListWithdrawals handles GET /api/user/withdrawals and answers 204 when there were no withdrawals.
func (h *BalanceHandler) ListWithdrawals(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		c.Status(http.StatusInternalServerError)
		return
	}

	withdrawals, err := h.balance.ListWithdrawals(c.Request.Context(), userID)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if len(withdrawals) == 0 {
		c.Status(http.StatusNoContent)
		return
	}

	response := make([]withdrawalResponse, 0, len(withdrawals))
	for _, withdrawal := range withdrawals {
		response = append(response, withdrawalResponse{
			Order:       withdrawal.OrderNumber,
			Sum:         withdrawal.Sum,
			ProcessedAt: withdrawal.ProcessedAt,
		})
	}

	c.JSON(http.StatusOK, response)
}
