// Package middleware provides the gin middleware used by the loyalty service.
package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/auth"
)

const userIDKey = "userID"

// BearerPrefix is the scheme prefix expected in the Authorization header.
const BearerPrefix = "Bearer "

// Auth rejects requests without a valid bearer token and stores the authenticated user ID in the context.
func Auth(tokens *auth.TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, BearerPrefix) {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}

		raw := strings.TrimSpace(strings.TrimPrefix(header, BearerPrefix))
		if raw == "" {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}

		userID, err := tokens.Parse(raw)
		if err != nil {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}

		c.Set(userIDKey, userID)
		c.Next()
	}
}

// UserIDFromContext returns the user ID stored by Auth, reporting false when it is absent.
func UserIDFromContext(c *gin.Context) (int64, bool) {
	value, ok := c.Get(userIDKey)
	if !ok {
		return 0, false
	}

	userID, ok := value.(int64)
	return userID, ok
}
