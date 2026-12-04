// Package handlers implements the HTTP handlers of the loyalty API.
package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/auth"
	"github.com/iriscript/gofermart-loyalty/internal/middleware"
	"github.com/iriscript/gofermart-loyalty/internal/services"
)

// UserHandler serves registration and login.
type UserHandler struct {
	users *services.UserService
}

// NewUserHandler returns a UserHandler backed by users.
func NewUserHandler(users *services.UserService) *UserHandler {
	return &UserHandler{
		users: users,
	}
}

// Register handles POST /api/user/register and returns an access token on success.
func (h *UserHandler) Register(c *gin.Context) {
	req, ok := bindCredentials(c)
	if !ok {
		return
	}

	token, err := h.users.Register(c.Request.Context(), req.Login, req.Password)
	if err != nil {
		if errors.Is(err, services.ErrLoginTaken) {
			c.Status(http.StatusConflict)
			return
		}
		c.Status(http.StatusInternalServerError)
		return
	}

	respondWithToken(c, token)
}

// Login handles POST /api/user/login and returns an access token on success.
func (h *UserHandler) Login(c *gin.Context) {
	req, ok := bindCredentials(c)
	if !ok {
		return
	}

	token, err := h.users.Login(c.Request.Context(), req.Login, req.Password)
	if err != nil {
		if errors.Is(err, services.ErrInvalidCredentials) {
			c.Status(http.StatusUnauthorized)
			return
		}
		c.Status(http.StatusInternalServerError)
		return
	}

	respondWithToken(c, token)
}

func bindCredentials(c *gin.Context) (credentialsRequest, bool) {
	var req credentialsRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.Status(http.StatusBadRequest)
		return credentialsRequest{}, false
	}
	if auth.PasswordTooLong(req.Password) {
		c.Status(http.StatusBadRequest)
		return credentialsRequest{}, false
	}

	return req, true
}

func respondWithToken(c *gin.Context, token string) {
	c.Header("Authorization", middleware.BearerPrefix+token)
	c.Status(http.StatusOK)
}
