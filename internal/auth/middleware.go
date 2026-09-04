package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// AuthMiddleware intercepts requests to ensure valid JWT authentication when auth is enabled
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 1. If auth is not enabled, pass directly
		if !DefaultManager.IsEnabled() {
			c.Next()
			return
		}

		path := c.Request.URL.Path

		// 2. Allow non-API frontend assets to pass freely so the SPA app can render
		if !strings.HasPrefix(path, "/api/") {
			c.Next()
			return
		}

		// 3. Whitelisted API endpoints
		if path == "/api/auth/status" || path == "/api/auth/login" {
			c.Next()
			return
		}

		// 4. Extract token from Header, Query, or Cookie
		token := extractToken(c)
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error":        "Unauthorized",
				"authRequired": true,
			})
			return
		}

		// 5. Verify Token
		claims, err := DefaultManager.VerifyToken(token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error":        "Token expired or invalid",
				"authRequired": true,
			})
			return
		}

		c.Set("username", claims.Subject)
		c.Next()
	}
}

func extractToken(c *gin.Context) string {
	// A. Check Authorization header
	authHeader := c.GetHeader("Authorization")
	if authHeader != "" {
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			return strings.TrimSpace(parts[1])
		}
		return strings.TrimSpace(authHeader)
	}

	// B. Check URL query param (for WebSocket and SSE EventSource)
	if qToken := c.Query("token"); qToken != "" {
		return strings.TrimSpace(qToken)
	}

	// C. Check Cookie
	if cookie, err := c.Cookie("easypanel_token"); err == nil && cookie != "" {
		return strings.TrimSpace(cookie)
	}

	return ""
}
