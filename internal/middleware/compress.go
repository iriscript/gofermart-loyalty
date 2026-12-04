package middleware

import (
	"compress/gzip"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type compressWriter struct {
	gin.ResponseWriter
	zw *gzip.Writer
}

// Write compresses data, starting the gzip stream on the first non-empty write.
func (w *compressWriter) Write(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}

	if w.zw == nil {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Del("Content-Length")
		w.zw = gzip.NewWriter(w.ResponseWriter)
	}

	return w.zw.Write(data)
}

// WriteString compresses s through Write.
func (w *compressWriter) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

func (w *compressWriter) close() error {
	if w.zw == nil {
		return nil
	}

	return w.zw.Close()
}

// Compress decompresses gzip request bodies and compresses responses for clients that accept gzip.
func Compress() gin.HandlerFunc {
	return func(c *gin.Context) {
		if acceptsGzip(c.GetHeader("Content-Encoding")) {
			zr, err := gzip.NewReader(c.Request.Body)
			if err != nil {
				c.AbortWithStatus(http.StatusBadRequest)
				return
			}
			defer func() {
				_ = zr.Close()
			}()

			c.Request.Body = zr
			c.Request.Header.Del("Content-Encoding")
			c.Request.Header.Del("Content-Length")
			c.Request.ContentLength = -1
		}

		c.Writer.Header().Add("Vary", "Accept-Encoding")

		if !acceptsGzip(c.GetHeader("Accept-Encoding")) {
			c.Next()
			return
		}

		writer := &compressWriter{ResponseWriter: c.Writer}
		c.Writer = writer
		defer func() {
			_ = writer.close()
		}()

		c.Next()
	}
}

func acceptsGzip(header string) bool {
	return strings.Contains(strings.ToLower(header), "gzip")
}
