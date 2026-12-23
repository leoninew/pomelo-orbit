package cloudflare

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	dnsdto "github.com/leoninew/pomelo-orbit/internal/application/dns/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := New()
	client.baseUrl = server.URL
	return client
}

func TestListZonesReadsAllPages(t *testing.T) {
	calls := 0
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer test-token" || r.URL.Path != "/zones" || r.URL.Query().Get("per_page") != "50" {
			t.Errorf("unexpected request %s", r.URL)
		}
		name := "first.test"
		if r.URL.Query().Get("page") == "2" {
			name = "second.test"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"result": []map[string]any{{
				"id":          name,
				"name":        name,
				"status":      "active",
				"modified_on": "2026-10-06T09:32:49.123456Z",
				"account":     map[string]string{"id": "acct-1"},
			}},
			"result_info": map[string]int{"total_pages": 2},
		})
	})
	zones, err := client.ListZones(context.Background(), "test-token")
	if err != nil || len(zones) != 2 || zones[1].Name != "second.test" || zones[1].Status != "active" || zones[1].AccountId != "acct-1" || zones[1].UpdatedAt.IsZero() || calls != 2 {
		t.Fatalf("zones=%#v calls=%d err=%v", zones, calls, err)
	}
}

func TestZoneReadsSingleZoneMetadataAndErrors(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.EscapedPath() != "/zones/..%2Fzone" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"id":"z1","name":"example.test","status":"pending","modified_on":"2026-10-06T09:32:49Z","account":{"id":"acct-9"}}}`))
	})
	got, err := client.Zone(context.Background(), "test-token", "../zone")
	if err != nil || got.Id != "z1" || got.Name != "example.test" || got.Status != "pending" || got.AccountId != "acct-9" || got.UpdatedAt.IsZero() {
		t.Fatalf("zone=%#v err=%v", got, err)
	}

	notFound := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	if _, err := notFound.Zone(context.Background(), "test-token", "z1"); !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("404 err=%v, want KindNotFound", err)
	}

	failed := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":false}`))
	})
	if _, err := failed.Zone(context.Background(), "test-token", "z1"); !apperror.IsKind(err, apperror.KindUnavailable) {
		t.Fatalf("failed envelope err=%v, want KindUnavailable", err)
	}
}

func TestListARecordsFiltersAndPaginates(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.URL.Path != "/zones/zone/dns_records" || query.Get("name.contains") != "api" || query.Get("type") != "A" || query.Get("page") != "2" || query.Get("per_page") != "10" || query.Has("order") || query.Has("direction") || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("unexpected request %s", r.URL)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": []record{{Id: "record", Type: "A", Content: "192.0.2.1", TTL: 300, Proxiable: true}}, "result_info": map[string]int{"total_count": 11}})
	})
	page, err := client.ListRecords(context.Background(), "test-token", "zone", []string{"A"}, "api", 2, 10)
	if err != nil || page.Total != 11 || page.Page != 2 || page.PerPage != 10 || len(page.Items) != 1 || page.Items[0].Content != "192.0.2.1" || !page.Items[0].Proxiable {
		t.Fatalf("page=%#v err=%v", page, err)
	}
}

func TestListAllRecordsOmitsTypeAndPreservesOrder(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.URL.Path != "/zones/zone/dns_records" || query.Has("type") || query.Has("order") || query.Has("direction") || query.Get("page") != "1" || query.Get("per_page") != "20" {
			t.Errorf("unexpected request %s", r.URL)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"result": []record{
				{Id: "r-txt", Name: "z.example.test", Type: "TXT", Content: "v=spf1 ~all", TTL: 1},
				{Id: "r-cname", Name: "a.example.test", Type: "CNAME", Content: "target.example.test", TTL: 1},
				{Id: "r-a", Name: "m.example.test", Type: "A", Content: "192.0.2.1", TTL: 300},
			},
			"result_info": map[string]int{"total_count": 3},
		})
	})
	page, err := client.ListRecords(context.Background(), "test-token", "zone", nil, "", 1, 20)
	if err != nil || page.Total != 3 || len(page.Items) != 3 {
		t.Fatalf("page=%#v err=%v", page, err)
	}
	if page.Items[0].Id != "r-txt" || page.Items[1].Id != "r-cname" || page.Items[2].Id != "r-a" {
		t.Fatalf("order changed: %#v", page.Items)
	}
}

func TestListMultipleRecordTypesFiltersAcrossPagesAndPaginates(t *testing.T) {
	calls := 0
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		query := r.URL.Query()
		if r.URL.Path != "/zones/zone/dns_records" || query.Has("type") || query.Get("name.contains") != "api" || query.Get("per_page") != "100" {
			t.Errorf("unexpected request %s", r.URL)
		}
		switch query.Get("page") {
		case "1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"result": []record{
					{Id: "r-txt", Name: "api.example.test", Type: "TXT", Content: "v=spf1"},
					{Id: "r-a1", Name: "api-1.example.test", Type: "A", Content: "192.0.2.1"},
					{Id: "r-cname1", Name: "api-2.example.test", Type: "CNAME", Content: "target.example.test"},
				},
				"result_info": map[string]int{"total_pages": 2, "total_count": 5},
			})
		case "2":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"result": []record{
					{Id: "r-mx", Name: "api.example.test", Type: "MX", Content: "mail.example.test"},
					{Id: "r-a2", Name: "api-3.example.test", Type: "A", Content: "192.0.2.2"},
				},
				"result_info": map[string]int{"total_pages": 2, "total_count": 5},
			})
		default:
			t.Errorf("unexpected page %s", query.Get("page"))
		}
	})
	page, err := client.ListRecords(context.Background(), "test-token", "zone", []string{"A", "CNAME"}, "api", 2, 2)
	if err != nil || calls != 2 || page.Total != 3 || page.Page != 2 || page.PerPage != 2 || len(page.Items) != 1 || page.Items[0].Id != "r-a2" {
		t.Fatalf("page=%#v calls=%d err=%v", page, calls, err)
	}
}

func TestUpdateARecordPatchesOnlyEditableFields(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/zones/zone/dns_records/record" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if len(body) != 5 || body["name"] != "api.example.test" || body["type"] != "A" || body["content"] != "192.0.2.2" || body["ttl"] != float64(300) || body["proxied"] != false {
			t.Errorf("PATCH body=%#v", body)
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"id":"record","name":"api.example.test","type":"A","content":"192.0.2.2","ttl":300,"proxied":false,"proxiable":true,"comment":"keep","tags":["keep"]}}`))
	})
	record, err := client.UpdateRecord(context.Background(), "test-token", "zone", "record", "api.example.test", "A", dnsdto.UpdateRecordInput{Content: "192.0.2.2", TTL: 300})
	if err != nil || record.Name != "api.example.test" || record.Content != "192.0.2.2" || record.TTL != 300 {
		t.Fatalf("record=%#v err=%v", record, err)
	}
}

func TestCloudflareErrorsAreSanitizedAndWritesAreNotRetried(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		kind   apperror.Kind
	}{
		{"permission", 403, "secret-token upstream details", apperror.KindValidation},
		{"rate limit", 429, "secret-token upstream details", apperror.KindRateLimited},
		{"unavailable", 503, "secret-token upstream details", apperror.KindUnavailable},
		{"invalid response", 200, "secret-token upstream details", apperror.KindUnavailable},
		{"failed envelope", 200, `{"success":false,"errors":[{"message":"secret-token"}]}`, apperror.KindUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
				calls++
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			_, err := client.UpdateRecord(context.Background(), "secret-token", "zone", "record", "api.example.test", "A", dnsdto.UpdateRecordInput{Content: "192.0.2.2", TTL: 1})
			if !apperror.IsKind(err, tc.kind) || strings.Contains(err.Error(), "secret-token") || calls != 1 {
				t.Fatalf("err=%v calls=%d", err, calls)
			}
		})
	}
}

func TestCloudflareDoesNotFollowRedirects(t *testing.T) {
	redirected := false
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { redirected = true }))
	defer target.Close()
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	})
	_, err := client.ListZones(context.Background(), "secret-token")
	if err == nil || redirected {
		t.Fatalf("err=%v redirected=%v", err, redirected)
	}
}

func TestCreateARecordPostsFields(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/zones/zone/dns_records" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("request %s %s", r.Method, r.URL)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body) != 5 || body["name"] != "api.example.test" || body["type"] != "A" || body["content"] != "192.0.2.1" || body["ttl"] != float64(300) || body["proxied"] != false {
			t.Errorf("body=%#v", body)
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"id":"new","type":"A","name":"api.example.test","content":"192.0.2.1","ttl":300}}`))
	})
	result, err := client.CreateRecord(context.Background(), "test-token", "zone", dnsdto.CreateRecordInput{Name: "api.example.test", Type: "A", UpdateRecordInput: dnsdto.UpdateRecordInput{Content: "192.0.2.1", TTL: 300}})
	if err != nil || result.Id != "new" {
		t.Fatalf("result=%#v err=%v", result, err)
	}
}

func TestDeleteARecord(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/zones/zone/dns_records/record" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("request %s %s", r.Method, r.URL)
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"id":"record"}}`))
	})
	if err := client.DeleteRecord(context.Background(), "test-token", "zone", "record"); err != nil {
		t.Fatal(err)
	}
}

func TestCNAMEListCreateAndUpdate(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			if r.URL.Query().Get("type") != "CNAME" || r.URL.Query().Get("page") != "2" {
				t.Errorf("query=%s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"success":true,"result":[{"id":"record","type":"CNAME","content":"target.example.test"}],"result_info":{"total_count":1}}`))
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["type"] != "CNAME" || body["content"] != "target.example.test" || body["name"] != "alias.example.test" {
			t.Errorf("body=%#v", body)
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"id":"record","name":"alias.example.test","type":"CNAME","content":"target.example.test"}}`))
	})
	ctx := context.Background()
	page, err := client.ListRecords(ctx, "token", "zone", []string{"CNAME"}, "", 2, 10)
	if err != nil || len(page.Items) != 1 || page.Items[0].Type != "CNAME" {
		t.Fatalf("page=%#v err=%v", page, err)
	}
	input := dnsdto.CreateRecordInput{Name: "alias.example.test", Type: "CNAME", UpdateRecordInput: dnsdto.UpdateRecordInput{Content: "target.example.test", TTL: 300}}
	if _, err := client.CreateRecord(ctx, "token", "zone", input); err != nil {
		t.Fatal(err)
	}
	if _, err := client.UpdateRecord(ctx, "token", "zone", "record", input.Name, input.Type, input.UpdateRecordInput); err != nil {
		t.Fatal(err)
	}
}

func TestCloudflareConflictUsesSafeError(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"errors":[{"code":81053,"message":"secret-token"}]}`))
	})
	_, err := client.CreateRecord(context.Background(), "secret-token", "zone", dnsdto.CreateRecordInput{})
	if !apperror.IsKind(err, apperror.KindValidation) || !strings.Contains(err.Error(), "81053") || strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("err=%v", err)
	}
}

func TestCloudflareClientHardeningEdges(t *testing.T) {
	t.Run("nil and uninitialized client fail closed with KindInternal", func(t *testing.T) {
		var nilClient *Client
		if _, err := nilClient.ListZones(t.Context(), "token"); !apperror.IsKind(err, apperror.KindInternal) {
			t.Fatalf("nil client err = %v, want KindInternal", err)
		}
		if _, err := (&Client{}).ListZones(t.Context(), "token"); !apperror.IsKind(err, apperror.KindInternal) {
			t.Fatalf("zero client err = %v, want KindInternal", err)
		}
	})

	t.Run("3xx maps to KindUnavailable before 4xx validation", func(t *testing.T) {
		client := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "https://example.invalid/redirect")
			w.WriteHeader(http.StatusFound)
		})
		if _, err := client.ListZones(t.Context(), "token"); !apperror.IsKind(err, apperror.KindUnavailable) {
			t.Fatalf("302 err = %v, want KindUnavailable", err)
		}
	})

	t.Run("404 maps to KindNotFound and 4xx error codes format safely", func(t *testing.T) {
		client404 := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		})
		if _, err := client404.Record(t.Context(), "token", "zone", "rec"); !apperror.IsKind(err, apperror.KindNotFound) {
			t.Fatalf("404 err = %v, want KindNotFound", err)
		}

		clientCode := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"errors":[{"code":1004,"message":"secret-token"}]}`))
		})
		_, err := clientCode.CreateRecord(t.Context(), "secret-token", "zone", dnsdto.CreateRecordInput{})
		if !apperror.IsKind(err, apperror.KindValidation) || !strings.Contains(err.Error(), "(error 1004)") || strings.Contains(err.Error(), "secret-token") {
			t.Fatalf("code 1004 err = %v", err)
		}

		clientZero := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"errors":[{"code":0,"message":"secret-token"}]}`))
		})
		_, err = clientZero.CreateRecord(t.Context(), "secret-token", "zone", dnsdto.CreateRecordInput{})
		if !apperror.IsKind(err, apperror.KindValidation) || strings.Contains(err.Error(), "(error 0)") || strings.Contains(err.Error(), "secret-token") {
			t.Fatalf("code 0 err = %v", err)
		}
	})

	t.Run("zoneId and recordId are path-escaped", func(t *testing.T) {
		var escapedPaths []string
		client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			escapedPaths = append(escapedPaths, r.URL.EscapedPath())
			_, _ = w.Write([]byte(`{"success":true,"result":{"id":"rec","type":"A"}}`))
		})
		if _, err := client.Record(t.Context(), "token", "../zone/x", "rec?a=1/b"); err != nil {
			t.Fatal(err)
		}
		if len(escapedPaths) != 1 || escapedPaths[0] != "/zones/..%2Fzone%2Fx/dns_records/rec%3Fa=1%2Fb" {
			t.Fatalf("escapedPaths = %#v", escapedPaths)
		}
	})

	t.Run("ListZones terminates early on empty page and fails when exceeding maxZonePages", func(t *testing.T) {
		emptyCalls := 0
		emptyClient := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
			emptyCalls++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success":     true,
				"result":      []zone{},
				"result_info": map[string]int{"total_pages": 50},
			})
		})
		zones, err := emptyClient.ListZones(t.Context(), "token")
		if err != nil || len(zones) != 0 || emptyCalls != 1 {
			t.Fatalf("empty page zones=%#v calls=%d err=%v", zones, emptyCalls, err)
		}

		capCalls := 0
		capClient := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
			capCalls++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success":     true,
				"result":      []zone{{Id: "z", Name: "z.test"}},
				"result_info": map[string]int{"total_pages": maxZonePages + 5},
			})
		})
		if _, err := capClient.ListZones(t.Context(), "token"); !apperror.IsKind(err, apperror.KindUnavailable) || capCalls != maxZonePages {
			t.Fatalf("cap err=%v calls=%d want=%d", err, capCalls, maxZonePages)
		}
	})

	t.Run("ListRecords rejects unexpected record type from upstream", func(t *testing.T) {
		client := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"success":true,"result":[{"id":"r1","type":"TXT","content":"v=spf1"}],"result_info":{"total_count":1}}`))
		})
		if _, err := client.ListRecords(t.Context(), "token", "zone", []string{"A"}, "", 1, 20); !apperror.IsKind(err, apperror.KindUnavailable) {
			t.Fatalf("unexpected record type err = %v, want KindUnavailable", err)
		}
	})

	t.Run("ListRecords with multiple types fails when exceeding maxRecordPages", func(t *testing.T) {
		capCalls := 0
		capClient := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
			capCalls++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success":     true,
				"result":      []record{{Id: "r1", Type: "A", Content: "192.0.2.1"}},
				"result_info": map[string]int{"total_pages": maxRecordPages + 2},
			})
		})
		if _, err := capClient.ListRecords(t.Context(), "token", "zone", []string{"A", "CNAME"}, "", 1, 20); !apperror.IsKind(err, apperror.KindUnavailable) || capCalls != maxRecordPages {
			t.Fatalf("cap err=%v calls=%d want=%d", err, capCalls, maxRecordPages)
		}
	})
}
