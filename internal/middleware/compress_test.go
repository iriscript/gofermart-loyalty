package middleware

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAcceptsGzip(t *testing.T) {
	tests := []struct {
		header string
		want   bool
	}{
		{header: "", want: false},
		{header: "gzip", want: true},
		{header: "GZIP", want: true},
		{header: "deflate, gzip", want: true},
		{header: "gzip;q=1.0, *;q=0.5", want: true},
		{header: "deflate", want: false},
		{header: "br", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.header, func(t *testing.T) {
			assert.Equal(t, tt.want, acceptsGzip(tt.header))
		})
	}
}

func gzipBytes(t *testing.T, payload string) []byte {
	t.Helper()

	var buf bytes.Buffer

	zw := gzip.NewWriter(&buf)
	_, err := zw.Write([]byte(payload))
	require.NoError(t, err)
	require.NoError(t, zw.Close())

	return buf.Bytes()
}

func TestCompressCompressesResponse(t *testing.T) {
	const payload = "the quick brown fox jumps over the lazy dog"

	engine := gin.New()
	engine.Use(Compress())
	engine.GET("/", func(c *gin.Context) {
		c.String(http.StatusOK, payload)
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "gzip", rec.Header().Get("Content-Encoding"))
	assert.Equal(t, "Accept-Encoding", rec.Header().Get("Vary"))
	assert.Empty(t, rec.Header().Get("Content-Length"))

	zr, err := gzip.NewReader(rec.Body)
	require.NoError(t, err)
	defer func() {
		_ = zr.Close()
	}()

	decompressed, err := io.ReadAll(zr)
	require.NoError(t, err)
	assert.Equal(t, payload, string(decompressed))
}

func TestCompressLeavesResponseUncompressed(t *testing.T) {
	const payload = "plain response"

	engine := gin.New()
	engine.Use(Compress())
	engine.GET("/", func(c *gin.Context) {
		c.String(http.StatusOK, payload)
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "deflate")

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, rec.Header().Get("Content-Encoding"))
	assert.Equal(t, "Accept-Encoding", rec.Header().Get("Vary"))
	assert.Equal(t, payload, rec.Body.String())
}

func TestCompressSkipsEmptyResponseBody(t *testing.T) {
	engine := gin.New()
	engine.Use(Compress())
	engine.GET("/", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Empty(t, rec.Header().Get("Content-Encoding"))
	assert.Empty(t, rec.Body.Bytes())
}

func TestCompressDecompressesRequest(t *testing.T) {
	const payload = "12345678903"

	var (
		gotBody           string
		gotContentEncode  string
		gotContentLength  int64
		gotContentLenHead string
	)

	engine := gin.New()
	engine.Use(Compress())
	engine.POST("/", func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		require.NoError(t, err)

		gotBody = string(body)
		gotContentEncode = c.Request.Header.Get("Content-Encoding")
		gotContentLength = c.Request.ContentLength
		gotContentLenHead = c.Request.Header.Get("Content-Length")

		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(gzipBytes(t, payload)))
	req.Header.Set("Content-Encoding", "gzip")

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, payload, gotBody)
	assert.Empty(t, gotContentEncode)
	assert.Empty(t, gotContentLenHead)
	assert.EqualValues(t, -1, gotContentLength)
}

func TestCompressRejectsBrokenGzipRequest(t *testing.T) {
	called := false

	engine := gin.New()
	engine.Use(Compress())
	engine.POST("/", func(*gin.Context) {
		called = true
	})

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte("not gzip at all")))
	req.Header.Set("Content-Encoding", "gzip")

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.False(t, called)
}

func TestCompressDecompressesRequestAndCompressesResponse(t *testing.T) {
	const payload = "round trip"

	engine := gin.New()
	engine.Use(Compress())
	engine.POST("/", func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		require.NoError(t, err)

		c.String(http.StatusOK, string(body))
	})

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(gzipBytes(t, payload)))
	req.Header.Set("Content-Encoding", "gzip")
	req.Header.Set("Accept-Encoding", "gzip")

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "gzip", rec.Header().Get("Content-Encoding"))

	zr, err := gzip.NewReader(rec.Body)
	require.NoError(t, err)
	defer func() {
		_ = zr.Close()
	}()

	decompressed, err := io.ReadAll(zr)
	require.NoError(t, err)
	assert.Equal(t, payload, string(decompressed))
}

func TestCompressWriteString(t *testing.T) {
	engine := gin.New()
	engine.Use(Compress())
	engine.GET("/", func(c *gin.Context) {
		n, err := c.Writer.WriteString("written as string")
		require.NoError(t, err)
		assert.Positive(t, n)
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	zr, err := gzip.NewReader(rec.Body)
	require.NoError(t, err)
	defer func() {
		_ = zr.Close()
	}()

	decompressed, err := io.ReadAll(zr)
	require.NoError(t, err)
	assert.Equal(t, "written as string", string(decompressed))
}

func TestCompressIgnoresEmptyWrite(t *testing.T) {
	engine := gin.New()
	engine.Use(Compress())
	engine.GET("/", func(c *gin.Context) {
		n, err := c.Writer.Write(nil)
		require.NoError(t, err)
		assert.Zero(t, n)

		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, rec.Header().Get("Content-Encoding"))
	assert.Empty(t, rec.Body.Bytes())
}
