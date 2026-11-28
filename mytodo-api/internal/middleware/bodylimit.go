package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// BodyLimit bounds JSON requests tightly and leaves just enough room for a
// single multipart attachment upload.
func BodyLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		limit := int64(2 << 20)
		if c.Request.Method == http.MethodPost && strings.Contains(c.Request.URL.Path, "/attachments") {
			limit = 34 << 20
		}
		if c.Request.ContentLength > limit {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "PAYLOAD_TOO_LARGE", "message": "Request body too large"})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		c.Next()
	}
}
