package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	app "github.com/xsama/context-fabric/internal/application"
)

func TestCloudEventEnvelopeRequiredFieldsMatchContracts(t *testing.T) {
	valid := `{"specversion":"1.0","id":"e1","source":"src1","type":"com.contextfabric.ingest.x.v1","data":{}}`
	if err := validateCloudEventEnvelope([]byte(valid)); err != nil {
		t.Fatalf("valid minimal CloudEvent: %v", err)
	}
	for _, bad := range []string{
		`{"id":"e1","source":"src1","type":"x","data":{}}`,
		`{"specversion":"1.0","id":"e1","source":"src1","data":{}}`,
		`{"specversion":"1.0","id":"e1","source":"src1","type":"x"}`,
		`{"specversion":"1.0","id":"e1","source":"src1","type":"com.contextfabric.lifecycle.changed.v1","data":{}}`,
		`{"specversion":"1.0","id":"e1","source":"src1","type":"com.contextfabric.ingest.test.v1","datacontenttype":"text/plain","data":{}}`,
	} {
		if err := validateCloudEventEnvelope([]byte(bad)); err == nil {
			t.Fatalf("expected required-field validation failure: %s", bad)
		}
	}
}

func TestMCPAndPRMCORSRequireConfiguredExactOrigin(t *testing.T) {
	t.Setenv("MCP_ALLOWED_ORIGINS", "https://ide.example")
	srv := New(&app.ApplicationService{})
	for _, tc := range []struct {
		path, method string
		want         int
	}{
		{"/mcp", http.MethodOptions, http.StatusNoContent},
		{"/.well-known/oauth-protected-resource", http.MethodOptions, http.StatusNoContent},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("Origin", "https://ide.example")
		if tc.path == "/mcp" {
			req.Header.Set("Access-Control-Request-Method", "POST")
		} else {
			req.Header.Set("Access-Control-Request-Method", "GET")
		}
		rr := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rr, req)
		if rr.Code != tc.want || rr.Header().Get("Access-Control-Allow-Origin") != "https://ide.example" {
			t.Fatalf("%s: status=%d ACAO=%q body=%s", tc.path, rr.Code, rr.Header().Get("Access-Control-Allow-Origin"), rr.Body.String())
		}
		if rr.Header().Get("Access-Control-Allow-Credentials") != "" {
			t.Fatalf("%s unexpectedly allows credentials", tc.path)
		}
	}
}

func TestMCPBrowserOriginAbsentFromAllowlistRejected(t *testing.T) {
	t.Setenv("MCP_ALLOWED_ORIGINS", "https://ide.example")
	srv := New(&app.ApplicationService{})
	req := httptest.NewRequest(http.MethodOptions, "/mcp", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Access-Control-Request-Method", "POST")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden || rr.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("status=%d ACAO=%q", rr.Code, rr.Header().Get("Access-Control-Allow-Origin"))
	}
}
