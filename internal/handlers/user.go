package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/configs"
)

type UserHandler struct {
	cfg *configs.Configuration
}

func NewUserHandler(cfg *configs.Configuration) *UserHandler {
	return &UserHandler{
		cfg: cfg,
	}
}

func (h *UserHandler) Register(c *gin.Context) {
	c.Status(http.StatusNotImplemented)
}

func (h *UserHandler) Login(c *gin.Context) {
	c.Status(http.StatusNotImplemented)
}
