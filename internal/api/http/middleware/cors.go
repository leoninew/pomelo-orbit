package middleware

import (
	"net/http"
	"strings"

	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"

	"github.com/gin-gonic/gin"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

const (
	corsAllowHeaders     = "Authorization, Content-Type"
	mcpCorsAllowHeaders  = corsAllowHeaders + ", Mcp-Session-Id, MCP-Protocol-Version, Last-Event-ID"
	mcpCorsExposeHeaders = "Mcp-Session-Id"
	corsAllowMethods     = "GET, POST, PUT, DELETE, OPTIONS"
	corsMaxAge           = "600"
	mcpEndpointPath      = "/api/mcp"
)

func Cors(allowedOrigins []string, apiPathPrefixes []string) gin.HandlerFunc {
	origins := parseCorsAllowedOrigins(allowedOrigins)
	return func(c *gin.Context) {
		if len(origins) == 0 {
			c.Next()
			return
		}

		origin := normalizeCorsOrigin(c.GetHeader("Origin"))
		if !isApiPath(c.Request.URL.Path, apiPathPrefixes) || origin == "" {
			c.Next()
			return
		}

		if origins[origin] {
			setCorsHeaders(c.Writer.Header(), origin, c.Request.URL.Path)
			if c.Request.Method == http.MethodOptions {
				c.AbortWithStatus(http.StatusNoContent)
				return
			}
			c.Next()
			return
		}

		if c.Request.Method == http.MethodOptions {
			transport.WriteError(c, apperror.New(apperror.KindForbidden, "CORS origin is not allowed."))
			return
		}
		c.Next()
	}
}

func parseCorsAllowedOrigins(values []string) map[string]bool {
	origins := make(map[string]bool)
	for _, item := range values {
		origin := normalizeCorsOrigin(item)
		if origin != "" {
			origins[origin] = true
		}
	}
	return origins
}

func isApiPath(path string, prefixes []string) bool {
	return hasApiPathPrefix(path, prefixes)
}

func hasApiPathPrefix(path string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

func normalizeCorsOrigin(value string) string {
	return strings.TrimRight(strings.TrimSpace(value), "/")
}

func setCorsHeaders(header http.Header, origin string, path string) {
	allowHeaders := corsAllowHeaders
	if path == mcpEndpointPath {
		allowHeaders = mcpCorsAllowHeaders
		header.Set("Access-Control-Expose-Headers", mcpCorsExposeHeaders)
	}
	header.Set("Access-Control-Allow-Origin", origin)
	header.Set("Access-Control-Allow-Headers", allowHeaders)
	header.Set("Access-Control-Allow-Methods", corsAllowMethods)
	header.Set("Access-Control-Max-Age", corsMaxAge)
	header.Add("Vary", "Origin")
}
