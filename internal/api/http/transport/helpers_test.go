package transport

import (
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/leoninew/pomelo-orbit/internal/application/variableview"
)

func TestClampInt32(t *testing.T) {
	if got := ClampInt32(-10); got != 0 {
		t.Fatalf("ClampInt32(-10) = %d, want 0", got)
	}
	if got := ClampInt32(42); got != 42 {
		t.Fatalf("ClampInt32(42) = %d, want 42", got)
	}
	if got := ClampInt32(math.MaxInt32 + 10); got != math.MaxInt32 {
		t.Fatalf("ClampInt32(overflow) = %d, want %d", got, math.MaxInt32)
	}
}

func TestProjectIdTrimsQueryParam(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodGet, "/?project_id=%20proj-1%20", nil)
	if got := ProjectId(ctx); got != "proj-1" {
		t.Fatalf("ProjectId() = %q, want proj-1", got)
	}
}

func TestVariableResponsesAndConfigurationResponse(t *testing.T) {
	empty := VariableResponses(nil)
	if empty == nil || len(empty) != 0 {
		t.Fatalf("VariableResponses(nil) = %#v, want non-nil empty slice", empty)
	}
	if VariableConfigurationResponse(nil) != nil {
		t.Fatal("VariableConfigurationResponse(nil) must return nil")
	}

	items := VariableResponses([]variableview.View{{
		Name:         "API_URL",
		Kind:         variableview.KindPipelineContext,
		Scope:        "stage",
		StageBinding: &variableview.StageBinding{StageId: "stage-1", StageName: "build"},
		Configuration: &variableview.Configuration{
			Description: "endpoint",
			Default:     "https://default.test",
			Value:       "https://value.test",
			Secret:      true,
			Editable:    true,
		},
	}})
	if len(items) != 1 || items[0].GetName() != "API_URL" || items[0].GetStageBinding().GetStageId() != "stage-1" {
		t.Fatalf("unexpected VariableResponses: %#v", items)
	}
	cfg := items[0].GetConfiguration()
	if cfg.GetDescription() != "endpoint" || cfg.GetDefault().GetStringValue() != "https://default.test" || cfg.GetValue().GetStringValue() != "https://value.test" || !cfg.GetSecret() || !cfg.GetEditable() {
		t.Fatalf("unexpected configuration: %#v", cfg)
	}
}
