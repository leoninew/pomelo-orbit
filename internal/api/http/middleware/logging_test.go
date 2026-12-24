package middleware

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"

	"github.com/gin-gonic/gin"
	"github.com/oklog/ulid/v2"

	"github.com/leoninew/pomelo-orbit/internal/api/http/requestid"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	authv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/auth"
)

const testBodyMaxBytes = 32

func TestLogRequestSkipsRepositoryCredentialBodies(t *testing.T) {
	const body = `{"data":"registry-user:registry-password"}`
	for _, path := range []string{"/api/repository-credential", "/api/repository-credential/import", "/api/repository-credential/id/export"} {
		t.Run(path, func(t *testing.T) {
			entries, response := runLoggedRequestWithConfig(t, LogRequestConfig{Enabled: true, RequestBodyLimit: 1024, ResponseBodyLimit: 1024}, http.MethodPost, path, "application/json", body, http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				data, err := io.ReadAll(request.Body)
				if err != nil || string(data) != body {
					t.Fatalf("request body did not reach handler: %v", err)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(data)
			}))
			started, completed := assertStartedAndCompleted(t, entries)
			assertLogMissing(t, started, "request_body")
			assertLogMissing(t, completed, "response_body")
			if response.Body.String() != body {
				t.Fatal("response body did not reach client")
			}
		})
	}
}

func TestLogRequestSkipsSensitiveAuthBodiesAndMasksGoogleCallbackURI(t *testing.T) {
	const reqBody = `{"email":"a@b.test","password":"top-secret-value","csrf_token":"csrf-secret"}`
	const respBody = `{"access_token":"jwt-secret-value","token":"pat-secret-value"}`
	for _, path := range []string{
		"/api/auth/login",
		"/api/auth/csrf-token",
		"/api/auth/google/callback",
		"/api/auth/password",
		"/api/auth/mcp-access-token",
		"/api/auth/mcp-access-token/tok-1",
	} {
		t.Run(path, func(t *testing.T) {
			entries, response := runLoggedRequestWithConfig(t, LogRequestConfig{Enabled: true, RequestBodyLimit: 1024, ResponseBodyLimit: 1024}, http.MethodPost, path, "application/json", reqBody, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data, err := io.ReadAll(r.Body)
				if err != nil || string(data) != reqBody {
					t.Fatalf("request body did not reach handler: %v", err)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(respBody))
			}))
			started, completed := assertStartedAndCompleted(t, entries)
			assertLogMissing(t, started, "request_body")
			assertLogMissing(t, completed, "response_body")
			if response.Body.String() != respBody {
				t.Fatal("response body did not reach client")
			}
		})
	}

	entries, _ := runLoggedRequestWithConfig(t, LogRequestConfig{Enabled: true, RequestBodyLimit: 1024, ResponseBodyLimit: 1024}, http.MethodGet, "/google/callback?code=oauth-secret-code&state=oauth-secret-state&redirect=%2F", "", "", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	started, completed := assertStartedAndCompleted(t, entries)
	for _, entry := range []map[string]any{started, completed} {
		uri, _ := entry["uri"].(string)
		if strings.Contains(uri, "oauth-secret-code") || strings.Contains(uri, "oauth-secret-state") {
			t.Fatalf("google callback URI leaked secrets: %q", uri)
		}
		if uri != "/google/callback?code=******&state=******&redirect=%2F" {
			t.Fatalf("unexpected sanitized URI: %q", uri)
		}
	}
}

func TestLogRequestSkipsTerminalBodiesAndMasksTerminalTicketURI(t *testing.T) {
	for _, path := range []string{"/api/environment/terminal/ticket", "/api/environment/terminal"} {
		t.Run(path, func(t *testing.T) {
			requestBody := `{"input":"terminal command"}`
			responseBody := `{"ticket":"secret-terminal-ticket"}`
			entries, recorder := runLoggedRequestWithConfig(t, LogRequestConfig{Enabled: true, RequestBodyLimit: 1024, ResponseBodyLimit: 1024}, http.MethodPost, path, "application/json", requestBody, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(responseBody))
			}))
			started, completed := assertStartedAndCompleted(t, entries)
			assertLogValue(t, started, "path", path)
			assertLogMissing(t, started, "request_body")
			assertLogMissing(t, completed, "response_body")
			if recorder.Body.String() != responseBody {
				t.Fatalf("response body did not reach client: %q", recorder.Body.String())
			}
		})
	}

	entries, _ := runLoggedRequestWithConfig(t, LogRequestConfig{Enabled: true, RequestBodyLimit: 1024, ResponseBodyLimit: 1024}, http.MethodGet, "/api/environment/terminal?project_id=proj-1&ticket=secret-terminal-ticket", "", "", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	started, completed := assertStartedAndCompleted(t, entries)
	for _, entry := range []map[string]any{started, completed} {
		uri, _ := entry["uri"].(string)
		if strings.Contains(uri, "secret-terminal-ticket") {
			t.Fatalf("terminal URI leaked ticket: %q", uri)
		}
		if uri != "/api/environment/terminal?project_id=proj-1&ticket=******" {
			t.Fatalf("unexpected sanitized terminal URI: %q", uri)
		}
	}
}

func TestLogRequestIncludesMetadata(t *testing.T) {
	entries, _ := runLoggedRequest(t, http.MethodGet, "/api/test?x=1", "", "", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	started, completed := assertStartedAndCompleted(t, entries)

	assertLogValue(t, started, "level", "INFO")
	assertLogValue(t, started, "method", http.MethodGet)
	assertLogValue(t, started, "path", "/api/test")
	assertLogValue(t, started, "uri", "/api/test?x=1")
	assertLogMissing(t, started, "query")
	if started["request_id"] == "" {
		t.Fatal("expected started request_id")
	}
	if started["remote_addr"] == "" {
		t.Fatal("expected started remote_addr")
	}
	assertLogValue(t, started, "user_agent", "test-agent")
	assertLogMissing(t, started, "status")
	assertLogMissing(t, started, "bytes")
	assertLogMissing(t, started, "duration_ms")
	assertLogMissing(t, started, "request_body")
	assertLogMissing(t, started, "response_body")

	assertLogValue(t, completed, "level", "INFO")
	assertLogValue(t, completed, "method", http.MethodGet)
	assertLogValue(t, completed, "path", "/api/test")
	assertLogValue(t, completed, "uri", "/api/test?x=1")
	assertLogMissing(t, completed, "query")
	assertLogNumber(t, completed, "status", http.StatusCreated)
	assertLogNumber(t, completed, "bytes", len(`{"ok":true}`))
	if _, ok := completed["duration_ms"]; !ok {
		t.Fatal("expected duration_ms")
	}
	if completed["request_id"] == "" {
		t.Fatal("expected completed request_id")
	}
	if completed["remote_addr"] == "" {
		t.Fatal("expected completed remote_addr")
	}
	assertLogValue(t, completed, "user_agent", "test-agent")
	assertLogValue(t, completed, "response_body", `{"ok":true}`)
}

func TestRequestIdPreservesIncomingValueAndGeneratesULID(t *testing.T) {
	cases := []struct {
		name      string
		requestId string
	}{
		{name: "preserves incoming request id", requestId: "upstream-request-1"},
		{name: "generates ulid"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			router := gin.New()
			router.Use(RequestId())
			var contextRequestId string
			router.GET("/", func(c *gin.Context) {
				contextRequestId = requestid.FromContext(c.Request.Context())
				transport.WriteError(c, transportError())
			})

			request := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.requestId != "" {
				request.Header.Set(requestid.HeaderName, tc.requestId)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			var response transport.ErrorResp
			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatalf("decode error response: %v", err)
			}
			if response.RequestId == "" || recorder.Header().Get(requestid.HeaderName) != response.RequestId {
				t.Fatalf("request id did not propagate: header=%q body=%q", recorder.Header().Get(requestid.HeaderName), response.RequestId)
			}
			if contextRequestId != response.RequestId {
				t.Fatalf("request context id did not propagate: context=%q body=%q", contextRequestId, response.RequestId)
			}
			if tc.requestId != "" && response.RequestId != tc.requestId {
				t.Fatalf("expected incoming request id %q, got %q", tc.requestId, response.RequestId)
			}
			if tc.requestId == "" {
				if _, err := ulid.ParseStrict(response.RequestId); err != nil {
					t.Fatalf("generated request id is not a ULID: %q: %v", response.RequestId, err)
				}
			}
		})
	}
}

func TestLogRequestKeepsInfoLevelForErrorStatus(t *testing.T) {
	entries, _ := runLoggedRequest(t, http.MethodGet, "/api/error", "", "", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(w, http.StatusInternalServerError, map[string]string{"error": "boom"})
	}))
	started, completed := assertStartedAndCompleted(t, entries)

	assertLogValue(t, started, "level", "INFO")
	assertLogValue(t, completed, "level", "INFO")
	assertLogNumber(t, completed, "status", http.StatusInternalServerError)
}

func transportError() error {
	return errors.New("database password=secret")
}

func TestLogRequestRecordsAssets(t *testing.T) {
	entries, _ := runLoggedRequest(t, http.MethodGet, "/assets/app.js", "", "", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	started, completed := assertStartedAndCompleted(t, entries)
	assertLogValue(t, started, "path", "/assets/app.js")
	assertLogNumber(t, completed, "status", http.StatusOK)
}

func TestLogRequestSkipsBodiesWhenLimitsDisabled(t *testing.T) {
	body := `{"name":"demo"}`
	entries, _ := runLoggedRequestWithConfig(t, LogRequestConfig{Enabled: true}, http.MethodPost, "/api/test", "application/json", body, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(w, http.StatusOK, map[string]string{"ok": "true"})
	}))
	started, completed := assertStartedAndCompleted(t, entries)

	assertLogMissing(t, started, "request_body")
	assertLogMissing(t, started, "response_body")
	assertLogMissing(t, completed, "request_body")
	assertLogMissing(t, completed, "response_body")
}

func TestLogRequestRecordsConfiguredBodyDirection(t *testing.T) {
	body := `{"name":"demo"}`
	cases := []struct {
		name              string
		requestBodyLimit  int
		responseBodyLimit int
		wantRequestBody   bool
		wantResponseBody  bool
	}{
		{name: "request only", requestBodyLimit: testBodyMaxBytes, wantRequestBody: true},
		{name: "response only", responseBodyLimit: testBodyMaxBytes, wantResponseBody: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entries, _ := runLoggedRequestWithConfig(t, LogRequestConfig{Enabled: true, RequestBodyLimit: tc.requestBodyLimit, ResponseBodyLimit: tc.responseBodyLimit}, http.MethodPost, "/api/test", "application/json", body, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				writeTestJSON(w, http.StatusOK, map[string]string{"ok": "true"})
			}))
			started, completed := assertStartedAndCompleted(t, entries)
			if tc.wantRequestBody {
				assertLogValue(t, started, "request_body", body)
			} else {
				assertLogMissing(t, started, "request_body")
			}
			if tc.wantResponseBody {
				if _, ok := completed["response_body"]; !ok {
					t.Fatalf("expected response body: %+v", completed)
				}
			} else {
				assertLogMissing(t, completed, "response_body")
			}
		})
	}
}

func TestLogRequestSkipsAllAccessLogsWhenDisabled(t *testing.T) {
	content, recorder := runLoggedRequestContentWithConfig(t, LogRequestConfig{}, http.MethodGet, "/api/test", "", "", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	if content != "" {
		t.Fatalf("expected no access log entries, got %s", content)
	}
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
}

func TestLogRequestRecordsJSONRequestBody(t *testing.T) {
	body := `{"name":"demo"}`
	var handlerBody string
	entries, _ := runLoggedRequest(t, http.MethodPost, "/api/test", "application/json", body, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(r.Body)
		handlerBody = buf.String()
		writeTestJSON(w, http.StatusOK, map[string]string{"ok": "true"})
	}))
	started, completed := assertStartedAndCompleted(t, entries)

	assertLogValue(t, started, "request_body", body)
	assertLogMissing(t, started, "response_body")
	assertLogMissing(t, completed, "request_body")
	if handlerBody != body {
		t.Fatalf("expected handler body %q, got %q", body, handlerBody)
	}
}

func TestLogRequestSkipsNonJSONRequestBody(t *testing.T) {
	entries, _ := runLoggedRequest(t, http.MethodPost, "/api/test", "text/plain", "plain text", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	started, completed := assertStartedAndCompleted(t, entries)

	assertLogMissing(t, started, "request_body")
	assertLogMissing(t, completed, "request_body")
}

func TestLogRequestRecordsJSONResponseBody(t *testing.T) {
	responseBody := `{"status":"ok"}`
	entries, recorder := runLoggedRequest(t, http.MethodGet, "/api/test", "", "", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(responseBody))
	}))
	started, completed := assertStartedAndCompleted(t, entries)

	assertLogMissing(t, started, "response_body")
	assertLogMissing(t, completed, "request_body")
	assertLogValue(t, completed, "response_body", responseBody)
	if recorder.Body.String() != responseBody {
		t.Fatalf("expected response body %q, got %q", responseBody, recorder.Body.String())
	}
}

func TestLogRequestRecordsProtoJSONResponseBody(t *testing.T) {
	var logBuffer bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuffer, nil))
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequestId())
	router.Use(RealIP())
	router.Use(LogRequest(logger, testLogRequestConfig()))
	router.GET("/api/test", func(c *gin.Context) {
		transport.WriteProtoJSON(c, http.StatusOK, &authv1.TokenResp{AccessToken: "token"})
	})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/test", nil))
	_, completed := assertStartedAndCompleted(t, decodeLogEntries(t, logBuffer.String()))
	responseBody, ok := completed["response_body"].(string)
	if !ok || !strings.Contains(responseBody, `"access_token":"token"`) {
		t.Fatalf("expected proto JSON response body, got %#v", completed["response_body"])
	}
}

func TestLogRequestSplitsRequestAndResponseBodies(t *testing.T) {
	requestBody := `{"name":"demo"}`
	responseBody := `{"status":"ok"}`
	entries, _ := runLoggedRequest(t, http.MethodPost, "/api/test", "application/json", requestBody, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(responseBody))
	}))
	started, completed := assertStartedAndCompleted(t, entries)

	assertLogValue(t, started, "request_body", requestBody)
	assertLogMissing(t, started, "response_body")
	assertLogMissing(t, completed, "request_body")
	assertLogValue(t, completed, "response_body", responseBody)
}

func TestLogRequestSkipsNonJSONResponseBody(t *testing.T) {
	entries, _ := runLoggedRequest(t, http.MethodGet, "/api/test", "", "", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("plain text"))
	}))
	started, completed := assertStartedAndCompleted(t, entries)

	assertLogMissing(t, started, "response_body")
	assertLogMissing(t, completed, "response_body")
}

func TestLogRequestTruncatesResponseBodyByConfiguredBytes(t *testing.T) {
	responseBody := `{"value":"` + strings.Repeat("好", testBodyMaxBytes) + `"}`
	entries, _ := runLoggedRequest(t, http.MethodGet, "/api/test", "", "", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(responseBody))
	}))
	_, completed := assertStartedAndCompleted(t, entries)

	loggedBody, ok := completed["response_body"].(string)
	if !ok {
		t.Fatalf("expected response_body string: %+v", completed)
	}
	assertTruncatedBody(t, loggedBody)
}

func TestLogRequestMasksPrivateKeysAndPreservesBodies(t *testing.T) {
	requestBody := `{"private_key":"private-material-1234","private_key_passphrase":"private-passphrase-5678","token":"visible-token"}`
	responseBody := `{"deployment_ssh_private_key":"deployment-private-9012","deployment_ssh_key_passphrase":"deployment-passphrase-3456","token":"visible-token"}`
	var handlerBody string
	entries, recorder := runLoggedRequestWithConfig(t, LogRequestConfig{Enabled: true, RequestBodyLimit: 1024, ResponseBodyLimit: 1024}, http.MethodPost, "/api/test", "application/json", requestBody, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		handlerBody = string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(responseBody))
	}))
	started, completed := assertStartedAndCompleted(t, entries)
	assertLogValue(t, started, "request_body", `{"private_key":"******1234","private_key_passphrase":"******5678","token":"visible-token"}`)
	assertLogValue(t, completed, "response_body", `{"deployment_ssh_private_key":"******9012","deployment_ssh_key_passphrase":"******3456","token":"visible-token"}`)
	if handlerBody != requestBody {
		t.Fatalf("expected handler body %q, got %q", requestBody, handlerBody)
	}
	if recorder.Body.String() != responseBody {
		t.Fatalf("expected response body %q, got %q", responseBody, recorder.Body.String())
	}
}

func TestLogRequestMasksDNSApiTokenAndCertKey(t *testing.T) {
	requestBody := `{"api_token":"cf-project-token-1122","dns_api_token":"cf-secret-token-9876","cert_key":"-----BEGIN PRIVATE KEY-----abcd","pem_content":"-----BEGIN PRIVATE KEY-----wxyz","domain":"example.test"}`
	responseBody := `{"api_token":"cf-response-token-3344","defaults":{"dns_api_token":"global-token-4321"},"cert_key":"pem-key-5678","pem_content":"pem-body-1234"}`
	entries, recorder := runLoggedRequestWithConfig(t, LogRequestConfig{Enabled: true, RequestBodyLimit: 1024, ResponseBodyLimit: 1024}, http.MethodPost, "/api/project-initialization/gateway", "application/json", requestBody, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(responseBody))
	}))
	started, completed := assertStartedAndCompleted(t, entries)
	assertLogValue(t, started, "request_body", `{"api_token":"******1122","dns_api_token":"******9876","cert_key":"******abcd","pem_content":"******wxyz","domain":"example.test"}`)
	assertLogValue(t, completed, "response_body", `{"api_token":"******3344","defaults":{"dns_api_token":"******4321"},"cert_key":"******5678","pem_content":"******1234"}`)
	if recorder.Body.String() != responseBody {
		t.Fatalf("expected response body %q, got %q", responseBody, recorder.Body.String())
	}
}

func TestLogRequestMasksPasswordFieldsCompletely(t *testing.T) {
	requestBody := `{"username":"alice","password":"SuperSecretPass1234","old_password":"OldPass9876","new_password":"NewPass5432","current_password":"CurrPass1111"}`
	responseBody := `{"ok":true,"password":"LeakCheck9999"}`
	var handlerBody string
	entries, recorder := runLoggedRequestWithConfig(t, LogRequestConfig{Enabled: true, RequestBodyLimit: 1024, ResponseBodyLimit: 1024}, http.MethodPost, "/api/user", "application/json", requestBody, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		handlerBody = string(data)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(responseBody))
	}))
	started, completed := assertStartedAndCompleted(t, entries)
	assertLogValue(t, started, "request_body", `{"username":"alice","password":"******","old_password":"******","new_password":"******","current_password":"******"}`)
	assertLogValue(t, completed, "response_body", `{"ok":true,"password":"******"}`)
	for _, secretFragment := range []string{"SuperSecret", "1234", "OldPass", "9876", "NewPass", "5432", "CurrPass", "1111", "LeakCheck", "9999"} {
		if strings.Contains(started["request_body"].(string), secretFragment) || strings.Contains(completed["response_body"].(string), secretFragment) {
			t.Fatalf("password log leaked fragment %q: started=%q completed=%q", secretFragment, started["request_body"], completed["response_body"])
		}
	}
	if handlerBody != requestBody {
		t.Fatalf("expected handler body %q, got %q", requestBody, handlerBody)
	}
	if recorder.Body.String() != responseBody {
		t.Fatalf("expected response body %q, got %q", responseBody, recorder.Body.String())
	}
}

func TestLogRequestMasksTruncatedPrivateKeys(t *testing.T) {
	body := `{"private_key":"` + strings.Repeat("key-material", 10) + `1234"}`
	entries, _ := runLoggedRequest(t, http.MethodPost, "/api/test", "application/json", body, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	started, completed := assertStartedAndCompleted(t, entries)
	assertLogValue(t, started, "request_body", `{"private_key":"******"...`)
	assertLogValue(t, completed, "response_body", `{"private_key":"******"...`)
}

func TestLogRequestTruncatesRequestBodyByConfiguredBytesAndRestoresBody(t *testing.T) {
	requestBody := `{"value":"` + strings.Repeat("好", testBodyMaxBytes) + `"}`
	var handlerBody string
	entries, _ := runLoggedRequest(t, http.MethodPost, "/api/test", "application/json", requestBody, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(r.Body)
		handlerBody = buf.String()
		w.WriteHeader(http.StatusNoContent)
	}))
	started, completed := assertStartedAndCompleted(t, entries)

	loggedBody, ok := started["request_body"].(string)
	if !ok {
		t.Fatalf("expected request_body string: %+v", started)
	}
	assertLogMissing(t, completed, "request_body")
	assertTruncatedBody(t, loggedBody)
	if handlerBody != requestBody {
		t.Fatalf("expected handler body %q, got %q", requestBody, handlerBody)
	}
}

func TestLogRequestLogsRecoveredPanicAsInfo(t *testing.T) {
	var logBuffer bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuffer, nil))
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequestId())
	router.Use(RealIP())
	router.Use(LogRequest(logger, testLogRequestConfig()))
	router.Use(Recovery(logger))
	router.GET("/api/panic", func(c *gin.Context) {
		panic("boom")
	})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/panic", nil))
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", recorder.Code)
	}
	entries := decodeLogEntries(t, logBuffer.String())
	if len(entries) != 4 {
		t.Fatalf("expected 4 log entries, got %d: %+v", len(entries), entries)
	}
	started, recovery, failed, completed := entries[0], entries[1], entries[2], entries[3]
	assertLogValue(t, started, "level", "INFO")
	assertLogValue(t, recovery, "level", "ERROR")
	assertLogValue(t, recovery, "msg", "http panic recovered")
	assertLogValue(t, recovery, "request_id", started["request_id"].(string))
	assertLogValue(t, failed, "level", "ERROR")
	assertLogValue(t, failed, "msg", "request failed")
	assertLogValue(t, failed, "request_id", started["request_id"].(string))
	assertLogNumber(t, failed, "status", http.StatusInternalServerError)
	assertLogValue(t, failed, "error", "panic: boom")
	assertLogValue(t, completed, "level", "INFO")
	assertLogNumber(t, completed, "status", http.StatusInternalServerError)
	var response transport.ErrorResp
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode recovery error response: %v", err)
	}
	if response.Code != "internal_error" || response.Error != "Internal server error." || response.RequestId != started["request_id"] {
		t.Fatalf("unexpected recovery error response: %+v", response)
	}
}

func TestLogRequestPreservesFailureCauseWithoutResponseBodyCapture(t *testing.T) {
	for _, test := range []struct {
		name, level, code, message string
		err                        error
		status                     int
	}{
		{
			name: "state conflict", level: "WARN", status: http.StatusConflict,
			code: "service_runtime_directory_missing", message: "Deploy the service before using runtime operations.",
			err: apperror.WrapWithCode(apperror.KindConflict, "service_runtime_directory_missing", "Deploy the service before using runtime operations.", errors.New("service_id=service-1 runtime_directory is empty")),
		},
		{
			name: "unexpected failure", level: "ERROR", status: http.StatusInternalServerError,
			code: "internal_error", message: "Internal server error.",
			err: errors.New("database operation failed: internal diagnostics"),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var logBuffer bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logBuffer, nil))
			gin.SetMode(gin.TestMode)
			router := gin.New()
			router.Use(RequestId(), LogRequest(logger, LogRequestConfig{Enabled: true}))
			router.POST("/api/application/:app_id/stop", func(c *gin.Context) {
				transport.WriteError(c, test.err)
			})
			request := httptest.NewRequest(http.MethodPost, "/api/application/app-1/stop?project_id=project-1", nil)
			request.Header.Set(RequestIdHeader, "failure-request")
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)
			if recorder.Code != test.status {
				t.Fatalf("status=%d, want %d", recorder.Code, test.status)
			}
			var response transport.ErrorResp
			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.code || response.Error != test.message || response.RequestId != "failure-request" || recorder.Header().Get(RequestIdHeader) != response.RequestId {
				t.Fatalf("unexpected failure response: %+v", response)
			}
			entries := decodeLogEntries(t, logBuffer.String())
			if len(entries) != 3 {
				t.Fatalf("expected started, failed and completed logs, got %+v", entries)
			}
			failed := entries[1]
			assertLogValue(t, failed, "msg", "request failed")
			assertLogValue(t, failed, "level", test.level)
			assertLogValue(t, failed, "code", test.code)
			assertLogValue(t, failed, "request_id", response.RequestId)
			assertLogValue(t, failed, "error", test.err.Error())
			assertLogNumber(t, failed, "status", test.status)
			assertLogMissing(t, entries[2], "response_body")
		})
	}
}

func runLoggedRequest(t *testing.T, method string, target string, contentType string, body string, handler http.Handler) ([]map[string]any, *httptest.ResponseRecorder) {
	t.Helper()
	return runLoggedRequestWithConfig(t, testLogRequestConfig(), method, target, contentType, body, handler)
}

func runLoggedRequestWithConfig(t *testing.T, cfg LogRequestConfig, method string, target string, contentType string, body string, handler http.Handler) ([]map[string]any, *httptest.ResponseRecorder) {
	t.Helper()
	content, recorder := runLoggedRequestContentWithConfig(t, cfg, method, target, contentType, body, handler)
	return decodeLogEntries(t, content), recorder
}

func runLoggedRequestContentWithConfig(t *testing.T, cfg LogRequestConfig, method string, target string, contentType string, body string, handler http.Handler) (string, *httptest.ResponseRecorder) {
	t.Helper()
	var logBuffer bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuffer, nil))
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequestId())
	router.Use(RealIP())
	router.Use(LogRequest(logger, cfg))
	router.NoRoute(func(c *gin.Context) {
		handler.ServeHTTP(c.Writer, c.Request)
	})

	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.Header.Set("User-Agent", "test-agent")
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return logBuffer.String(), recorder
}

func testLogRequestConfig() LogRequestConfig {
	return LogRequestConfig{Enabled: true, RequestBodyLimit: testBodyMaxBytes, ResponseBodyLimit: testBodyMaxBytes}
}

func decodeLogEntries(t *testing.T, content string) []map[string]any {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(content), "\n")
	if len(lines) == 0 || lines[0] == "" {
		t.Fatal("expected log entry")
	}
	entries := make([]map[string]any, 0, len(lines))
	for _, line := range lines {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("decode log entry: %v\n%s", err, content)
		}
		entries = append(entries, entry)
	}
	return entries
}

func assertStartedAndCompleted(t *testing.T, entries []map[string]any) (map[string]any, map[string]any) {
	t.Helper()
	if len(entries) != 2 {
		t.Fatalf("expected 2 log entries, got %d: %+v", len(entries), entries)
	}
	started := entries[0]
	completed := entries[1]
	assertLogValue(t, started, "msg", "request started")
	assertLogValue(t, completed, "msg", "request completed")
	if started["request_id"] != completed["request_id"] {
		t.Fatalf("expected matching request_id, got started=%#v completed=%#v", started["request_id"], completed["request_id"])
	}
	return started, completed
}

func assertLogValue(t *testing.T, entry map[string]any, key string, want string) {
	t.Helper()
	if got, ok := entry[key].(string); !ok || got != want {
		t.Fatalf("expected %s=%q, got %#v", key, want, entry[key])
	}
}

func assertLogNumber(t *testing.T, entry map[string]any, key string, want int) {
	t.Helper()
	got, ok := entry[key].(float64)
	if !ok || int(got) != want {
		t.Fatalf("expected %s=%d, got %#v", key, want, entry[key])
	}
}

func assertLogMissing(t *testing.T, entry map[string]any, key string) {
	t.Helper()
	if _, ok := entry[key]; ok {
		t.Fatalf("did not expect %s: %+v", key, entry)
	}
}

func assertTruncatedBody(t *testing.T, body string) {
	t.Helper()
	if !strings.HasSuffix(body, "...") {
		t.Fatalf("expected truncated body, got %q", body)
	}
	if !utf8.ValidString(body) {
		t.Fatalf("expected valid utf-8 body, got %q", body)
	}
	withoutSuffix := strings.TrimSuffix(body, "...")
	if len([]byte(withoutSuffix)) > testBodyMaxBytes {
		t.Fatalf("expected body within %d bytes, got %d", testBodyMaxBytes, len([]byte(withoutSuffix)))
	}
}

func writeTestJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func TestLogRequestSkipsSettingsConfigBodies(t *testing.T) {
	const secretValue = "super-secret-jwt-fernet-key-value"
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			reqBody := `{"revision":"rev-1","updates":[{"key":"jwt__secret_key","value":"` + secretValue + `"}]}`
			if method == http.MethodGet {
				reqBody = ""
			}
			content, recorder := runLoggedRequestContentWithConfig(t, testLogRequestConfig(), method, "/api/setting/config", "application/json", reqBody, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				writeTestJSON(w, http.StatusOK, map[string]any{
					"revision": "rev-2",
					"items":    []map[string]any{{"key": "jwt__secret_key", "value": secretValue}},
				})
			}))
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", recorder.Code)
			}
			if strings.Contains(content, secretValue) {
				t.Fatalf("expected /api/setting/config secret omitted from access logs, got %s", content)
			}
			entries := decodeLogEntries(t, content)
			started, completed := assertStartedAndCompleted(t, entries)
			assertLogMissing(t, started, "request_body")
			assertLogMissing(t, completed, "response_body")
		})
	}
}

func TestLogRequestLogsMidStreamSSEErrorAndSkipsSSEBuffering(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var logBuffer bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuffer, &slog.HandlerOptions{Level: slog.LevelDebug}))
	router := gin.New()
	router.Use(RequestId(), LogRequest(logger, testLogRequestConfig()))
	router.GET("/api/stream-500", func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream; charset=utf-8")
		c.Status(http.StatusOK)
		_, _ = c.Writer.WriteString("data: {\"type\":\"ready\"}\n\n")
		_ = c.Error(apperror.Wrap(apperror.KindUnavailable, "upstream failed", errors.New("eof")))
	})
	router.GET("/api/stream-400", func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream; charset=utf-8")
		c.Status(http.StatusOK)
		_, _ = c.Writer.WriteString("data: {\"type\":\"ready\"}\n\n")
		_ = c.Error(apperror.New(apperror.KindConflict, "source changed"))
	})

	// 5xx mid-stream error logged at ERROR level, no response_body buffered.
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stream-500", nil))
	entries := decodeLogEntries(t, logBuffer.String())
	if len(entries) != 3 {
		t.Fatalf("expected 3 log entries (started/failed/completed), got %d: %s", len(entries), logBuffer.String())
	}
	assertLogValue(t, entries[1], "msg", "request failed")
	assertLogValue(t, entries[1], "level", "ERROR")
	assertLogNumber(t, entries[1], "status", http.StatusOK)
	assertLogMissing(t, entries[2], "response_body")

	// 4xx mid-stream error logged at WARN level.
	logBuffer.Reset()
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stream-400", nil))
	entries = decodeLogEntries(t, logBuffer.String())
	if len(entries) != 3 {
		t.Fatalf("expected 3 log entries for 4xx stream error, got %d: %s", len(entries), logBuffer.String())
	}
	assertLogValue(t, entries[1], "msg", "request failed")
	assertLogValue(t, entries[1], "level", "WARN")
	assertLogMissing(t, entries[2], "response_body")
}

func TestLogRequestSkipsMCPBodiesAndAllowsSSEFlush(t *testing.T) {
	const reqBody = `{"jsonrpc":"2.0","method":"tools/call","params":{"name":"orbit_update_service_env","arguments":{"env":{"DB_PASSWORD":"mcp-secret-password"}}}}`
	const respBody = `{"jsonrpc":"2.0","result":{"pem":"-----BEGIN PRIVATE KEY-----mcp-secret-pem"}}`

	content, recorder := runLoggedRequestContentWithConfig(
		t,
		LogRequestConfig{Enabled: true, RequestBodyLimit: 1024, ResponseBodyLimit: 1024},
		http.MethodPost,
		"/api/mcp",
		"application/json",
		reqBody,
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			data, err := io.ReadAll(r.Body)
			if err != nil || string(data) != reqBody {
				t.Fatalf("MCP request body did not reach handler: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(respBody))
		}),
	)
	if recorder.Body.String() != respBody {
		t.Fatalf("MCP response body did not reach client: %q", recorder.Body.String())
	}
	if strings.Contains(content, "mcp-secret-password") || strings.Contains(content, "mcp-secret-pem") {
		t.Fatalf("MCP access log leaked payload secrets: %s", content)
	}
	started, completed := assertStartedAndCompleted(t, decodeLogEntries(t, content))
	assertLogMissing(t, started, "request_body")
	assertLogMissing(t, completed, "response_body")

	var sseLog bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&sseLog, nil))
	firstChunkSeen := make(chan struct{})
	flushErrCh := make(chan error, 1)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequestId(), LogRequest(logger, LogRequestConfig{Enabled: true, RequestBodyLimit: 1024, ResponseBodyLimit: 1024}))
	router.GET("/api/mcp", func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		c.Status(http.StatusOK)
		_, _ = c.Writer.WriteString("data: {\"step\":1}\n\n")
		rc := http.NewResponseController(c.Writer)
		if err := rc.Flush(); err != nil {
			flushErrCh <- err
			return
		}
		select {
		case <-firstChunkSeen:
		case <-c.Request.Context().Done():
			flushErrCh <- c.Request.Context().Err()
			return
		}
		_, _ = c.Writer.WriteString("data: {\"step\":2}\n\n")
		flushErrCh <- rc.Flush()
	})

	server := httptest.NewServer(router)
	defer server.Close()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/api/mcp", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	reader := bufio.NewReader(resp.Body)
	line1, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(line1, `"step":1`) {
		t.Fatalf("first flushed SSE line = %q, err = %v", line1, err)
	}
	close(firstChunkSeen)

	rest, err := io.ReadAll(reader)
	if err != nil || !strings.Contains(string(rest), `"step":2`) {
		t.Fatalf("remaining SSE body = %q, err = %v", string(rest), err)
	}
	select {
	case flushErr := <-flushErrCh:
		if flushErr != nil {
			t.Fatalf("ResponseController.Flush() error = %v", flushErr)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for SSE flush result")
	}

	sseEntries := decodeLogEntries(t, sseLog.String())
	sseStarted, sseCompleted := assertStartedAndCompleted(t, sseEntries)
	assertLogMissing(t, sseStarted, "request_body")
	assertLogMissing(t, sseCompleted, "response_body")
}
