package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestRequestLoggerPassesRequestThrough(t *testing.T) {
	called := false

	engine := gin.New()
	engine.Use(RequestLogger())
	engine.GET("/ping", func(c *gin.Context) {
		called = true
		c.String(http.StatusTeapot, "pong")
	})

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))

	assert.True(t, called)
	assert.Equal(t, http.StatusTeapot, rec.Code)
	assert.Equal(t, "pong", rec.Body.String())
}

func TestRequestLoggerDoesNotPanicOnAbort(t *testing.T) {
	engine := gin.New()
	engine.Use(RequestLogger())
	engine.GET("/", func(c *gin.Context) {
		c.AbortWithStatus(http.StatusUnauthorized)
	})

	rec := httptest.NewRecorder()

	assert.NotPanics(t, func() {
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	})
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}
