package middleware

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"mytodo/internal/auth"
	"mytodo/internal/model"
)

// Auth accepts either a browser session cookie (with CSRF protection) or a
// machine-to-machine Bearer token. A valid Bearer token is never mixed with a
// cookie identity.
func Auth(manager *auth.Manager, apiToken, cookieName string) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := strings.TrimSpace(c.GetHeader("Authorization"))
		if strings.HasPrefix(header, "Bearer ") {
			provided := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
			if apiToken != "" && subtle.ConstantTimeCompare([]byte(provided), []byte(apiToken)) == 1 {
				c.Set("auth_method", "api_token")
				c.Next()
				return
			}
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "UNAUTHORIZED", "message": "Invalid API token"})
			return
		}

		raw, err := c.Cookie(cookieName)
		if err != nil || raw == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "UNAUTHORIZED", "message": "Please sign in first"})
			return
		}
		user, session, authErr := manager.Authenticate(raw)
		if authErr != nil {
			clearSessionCookie(c, cookieName, manager.Config().CookieSecure)
			c.AbortWithStatusJSON(authErr.Status, gin.H{"error": authErr.Code, "message": authErr.Message})
			return
		}
		if isUnsafe(c.Request.Method) {
			provided := c.GetHeader("X-CSRF-Token")
			if provided == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(session.CSRFToken)) != 1 {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "CSRF_FAILED", "message": "Request verification failed. Please refresh the page and try again."})
				return
			}
		}
		c.Set("auth_user", user)
		c.Set("auth_session", session)
		c.Set("auth_method", "session")
		c.Next()
	}
}

func isUnsafe(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

func CurrentUser(c *gin.Context) *model.AuthUser {
	if v, ok := c.Get("auth_user"); ok {
		if u, ok := v.(*model.AuthUser); ok {
			return u
		}
	}
	return nil
}

func CurrentSession(c *gin.Context) *model.AuthSession {
	if v, ok := c.Get("auth_session"); ok {
		if s, ok := v.(*model.AuthSession); ok {
			return s
		}
	}
	return nil
}

func clearSessionCookie(c *gin.Context, name string, secure bool) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: name, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: secure, SameSite: http.SameSiteStrictMode,
	})
}
