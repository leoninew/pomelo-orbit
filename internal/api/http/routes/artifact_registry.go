package routes

import (
	"github.com/gin-gonic/gin"

	artifactregistryhandler "github.com/leoninew/pomelo-orbit/internal/api/http/handler/artifact_registry"
)

func (r Router) registerArtifactRegistry(engine *gin.Engine) {
	handler := artifactregistryhandler.New(r.deps.ArtifactRegistryService, r.deps.Authenticator)
	engine.GET("/api/artifact-registry", handler.List)
	engine.POST("/api/artifact-registry", handler.Create)
	engine.GET("/api/artifact-registry/:registry_id", handler.Get)
	engine.PUT("/api/artifact-registry/:registry_id", handler.Update)
	engine.DELETE("/api/artifact-registry/:registry_id", handler.Delete)
	engine.GET("/api/artifact-registry/:registry_id/artifact", handler.ListArtifacts)
}
