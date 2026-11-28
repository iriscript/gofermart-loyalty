package router

import (
	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/configs"
	"github.com/iriscript/gofermart-loyalty/internal/handlers"
)

func InitRouter(cfg *configs.Configuration) *gin.Engine {
	r := gin.Default()

	registerRoutes(r, cfg)

	return r
}

func registerRoutes(r *gin.Engine, cfg *configs.Configuration) {
	userHandler := handlers.NewUserHandler(cfg)
	orderHandler := handlers.NewOrderHandler(cfg)
	balanceHandler := handlers.NewBalanceHandler(cfg)

	api := r.Group("/api/user")

	api.POST("/register", userHandler.Register)
	api.POST("/login", userHandler.Login)

	api.POST("/orders", orderHandler.CreateOrder)
	api.GET("/orders", orderHandler.ListOrders)

	api.GET("/balance", balanceHandler.GetBalance)
	api.POST("/balance/withdraw", balanceHandler.Withdraw)
	api.GET("/withdrawals", balanceHandler.ListWithdrawals)
}
