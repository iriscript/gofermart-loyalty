package router

import (
	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/handlers"
)

type Handlers struct {
	User    *handlers.UserHandler
	Order   *handlers.OrderHandler
	Balance *handlers.BalanceHandler
	Auth    gin.HandlerFunc
}

func InitRouter(h Handlers) *gin.Engine {
	r := gin.Default()

	registerRoutes(r, h)

	return r
}

func registerRoutes(r *gin.Engine, h Handlers) {
	api := r.Group("/api/user")

	api.POST("/register", h.User.Register)
	api.POST("/login", h.User.Login)

	secured := api.Group("", h.Auth)

	secured.POST("/orders", h.Order.CreateOrder)
	secured.GET("/orders", h.Order.ListOrders)

	secured.GET("/balance", h.Balance.GetBalance)
	secured.POST("/balance/withdraw", h.Balance.Withdraw)
	secured.GET("/withdrawals", h.Balance.ListWithdrawals)
}
