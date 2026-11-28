package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/auth"
	"github.com/iriscript/gofermart-loyalty/internal/services"
)

type credentialsRequest struct {
	Login    string `json:"login" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type tokenResponse struct {
	Token string `json:"token"`
}

type UserHandler struct {
	users *services.UserService
}

func NewUserHandler(users *services.UserService) *UserHandler {
	return &UserHandler{
		users: users,
	}
}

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
	c.Header("Authorization", "Bearer "+token)
	c.JSON(http.StatusOK, tokenResponse{Token: token})
}
