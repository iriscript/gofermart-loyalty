// Package router wires the HTTP handlers of the loyalty service into a gin engine.
package router

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/handlers"
	"github.com/iriscript/gofermart-loyalty/internal/middleware"
	"github.com/rs/zerolog/log"
)

// Handlers collects everything InitRouter needs to register the service routes.
type Handlers struct {
	User    *handlers.UserHandler
	Order   *handlers.OrderHandler
	Balance *handlers.BalanceHandler
	Auth    gin.HandlerFunc
}

// InitRouter returns an engine serving the loyalty API with recovery, logging and compression applied.
func InitRouter(h Handlers) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)

	r := gin.New()
	r.Use(
		gin.CustomRecovery(recoverRequest),
		middleware.RequestLogger(),
		middleware.Compress(),
	)

	registerRoutes(r, h)

	return r
}

func recoverRequest(c *gin.Context, recovered any) {
	log.Error().
		Interface("panic", recovered).
		Str("method", c.Request.Method).
		Str("path", c.Request.URL.Path).
		Msg("recovered from panic")

	c.AbortWithStatus(http.StatusInternalServerError)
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
