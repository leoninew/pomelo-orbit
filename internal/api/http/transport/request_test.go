package transport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	repositoryv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/repository"
)

func TestDecodeJSONUsesProtoJSON(t *testing.T) {
	context := testContext(`{"name":"repo","repository_url":"https://example.test/repo.git"}`)
	var request repositoryv1.RepositoryCreateReq

	if err := DecodeJSON(context, &request); err != nil {
		t.Fatalf("DecodeJSON() error = %v", err)
	}
	if request.GetName() != "repo" || request.GetRepositoryUrl() != "https://example.test/repo.git" {
		t.Fatalf("unexpected decoded request: name=%q repository_url=%q", request.GetName(), request.GetRepositoryUrl())
	}
}

func TestDecodeJSONRejectsUnknownProtoFields(t *testing.T) {
	context := testContext(`{"name":"repo","unknown_field":"value"}`)
	var request repositoryv1.RepositoryCreateReq

	if err := DecodeJSON(context, &request); err == nil {
		t.Fatal("DecodeJSON() error = nil, want unknown field error")
	}
}

func TestDecodeJSONEnforcesMaxBytesAndPreventsDoubleWrite(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/test", func(c *gin.Context) {
		var request repositoryv1.RepositoryCreateReq
		if err := DecodeJSON(c, &request); err != nil {
			WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
			return
		}
		WriteProtoJSON(c, http.StatusOK, &request)
	})

	oversized := `{"name":"` + strings.Repeat("a", int(MaxJSONRequestBodyBytes)+16) + `"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(oversized))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413; body=%s", rec.Code, rec.Body.String())
	}
	var resp ErrorResp
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("expected single JSON ErrorResp, got err=%v body=%s", err, rec.Body.String())
	}
	if resp.Code != "payload_too_large" || resp.Error != "Request body is too large" {
		t.Fatalf("unexpected ErrorResp: %+v", resp)
	}
}

func testContext(body string) *gin.Context {
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	return context
}
