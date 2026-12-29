package middleware

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func CORS() gin.HandlerFunc {
	config := cors.DefaultConfig()
	config.AllowAllOrigins = true
	config.AllowMethods = []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"}
	config.AllowHeaders = []string{"*"}
	return cors.New(config)
}

func RelayCORS() gin.HandlerFunc {
	corsHandler := CORS()
	return func(c *gin.Context) {
		if isRelayCORSPath(c.Request.URL.Path) {
			corsHandler(c)
			return
		}
		c.Next()
	}
}

func isRelayCORSPath(path string) bool {
	if strings.HasPrefix(path, "/v1/") ||
		strings.HasPrefix(path, "/v1beta/") ||
		strings.HasPrefix(path, "/llm/v1/") ||
		strings.HasPrefix(path, "/pg/") ||
		strings.HasPrefix(path, "/mj/") ||
		strings.HasPrefix(path, "/dashboard/billing/") {
		return true
	}
	if path == "/api/usage/token" || strings.HasPrefix(path, "/api/usage/token/") ||
		path == "/api/log/token" || strings.HasPrefix(path, "/api/log/token/") {
		return true
	}
	if rest, ok := strings.CutPrefix(path, "/"); ok {
		if mode, _, hasMJ := strings.Cut(rest, "/mj/"); hasMJ && mode != "" && !strings.Contains(mode, "/") {
			return true
		}
	}
	return false
}

func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Next()
	}
}

func Version() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-New-Api-Version", common.Version)
		c.Next()
	}
}
