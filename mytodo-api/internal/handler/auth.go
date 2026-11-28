package handler

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"mytodo/internal/auth"
	"mytodo/internal/middleware"
)

type AuthHandler struct {
	mgr *auth.Manager
}

func NewAuth(mgr *auth.Manager) *AuthHandler { return &AuthHandler{mgr: mgr} }

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func authFail(c *gin.Context, err *auth.Error) {
	if err.RetryAfter > 0 {
		c.Header("Retry-After", strconv.Itoa(err.RetryAfter))
	}
	c.JSON(err.Status, gin.H{"error": err.Code, "message": err.Message})
}

func (h *AuthHandler) Login(c *gin.Context) {
	var in loginRequest
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "INVALID_JSON", "message": "Invalid request body"})
		return
	}
	result, authErr := h.mgr.Login(in.Username, in.Password, c.ClientIP(), c.GetHeader("User-Agent"))
	if authErr != nil {
		authFail(c, authErr)
		return
	}
	cfg := h.mgr.Config()
	maxAge := int(time.Until(result.ExpiresAt).Seconds())
	if maxAge < 1 {
		maxAge = 1
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name: cfg.CookieName, Value: result.Token, Path: "/", HttpOnly: true,
		Secure: cfg.CookieSecure, SameSite: http.SameSiteStrictMode,
		MaxAge: maxAge, Expires: result.ExpiresAt,
	})
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"user":       gin.H{"id": result.User.ID, "username": result.User.Username, "last_login_at": result.User.LastLoginAt},
		"csrf_token": result.Session.CSRFToken,
		"expires_at": result.ExpiresAt,
	}})
}

func (h *AuthHandler) Me(c *gin.Context) {
	user := middleware.CurrentUser(c)
	session := middleware.CurrentSession(c)
	if user == nil || session == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "UNAUTHORIZED", "message": "Please sign in first"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"user":       gin.H{"id": user.ID, "username": user.Username, "last_login_at": user.LastLoginAt},
		"csrf_token": session.CSRFToken,
		"expires_at": session.ExpiresAt,
	}})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	session := middleware.CurrentSession(c)
	if session != nil {
		_ = h.mgr.Logout(session.ID)
	}
	cfg := h.mgr.Config()
	http.SetCookie(c.Writer, &http.Cookie{
		Name: cfg.CookieName, Value: "", Path: "/", HttpOnly: true,
		Secure: cfg.CookieSecure, SameSite: http.SameSiteStrictMode,
		MaxAge: -1, Expires: time.Unix(1, 0),
	})
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"logged_out": true}})
}

func (h *AuthHandler) ChangePassword(c *gin.Context) {
	user := middleware.CurrentUser(c)
	session := middleware.CurrentSession(c)
	if user == nil || session == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "UNAUTHORIZED", "message": "Please sign in first"})
		return
	}
	var in struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "INVALID_JSON", "message": "Invalid request body"})
		return
	}
	if authErr := h.mgr.ChangePassword(user.ID, session.ID, in.CurrentPassword, in.NewPassword); authErr != nil {
		authFail(c, authErr)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"changed": true}})
}

var _ = errors.Is
