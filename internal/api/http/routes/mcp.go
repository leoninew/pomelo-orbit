package routes

import "github.com/gin-gonic/gin"

func (r Router) registerMCP(engine *gin.Engine) {
	if !r.cfg.MCP.HTTP.Enabled || r.deps.MCPHandler == nil {
		return
	}
	handler := gin.WrapH(r.deps.MCPHandler)
	engine.GET("/api/mcp", handler)
	engine.POST("/api/mcp", handler)
	engine.DELETE("/api/mcp", handler)
}
