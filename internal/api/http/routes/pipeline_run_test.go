package routes

import (
	"log/slog"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestPipelineRunAndArtifactRoutesContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	Router{logger: slog.New(slog.DiscardHandler)}.registerPipelineRun(engine)

	registered := make(map[string]bool)
	for _, route := range engine.Routes() {
		registered[route.Method+" "+route.Path] = true
	}

	for _, want := range []string{
		"GET /api/artifact",
		"GET /api/artifact/:artifact_id",
		"GET /api/pipeline-run/:run_id/output",
	} {
		if !registered[want] {
			t.Fatalf("missing expected route %q; registered=%v", want, registered)
		}
	}
	for _, forbidden := range []string{
		"GET /api/ci/artifact",
		"GET /api/ci/artifact/:artifact_id",
		"GET /api/ci/artifact-registry",
		"GET /api/pipeline-run/artifact",
		"GET /api/pipeline-run/artifact/:artifact_id",
		"GET /api/pipeline-run/:run_id/artifact",
		"DELETE /api/artifact",
		"DELETE /api/artifact/:artifact_id",
	} {
		if registered[forbidden] {
			t.Fatalf("forbidden route %q must not be registered", forbidden)
		}
	}
}
