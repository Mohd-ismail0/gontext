package mcp_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/xsama/context-fabric/internal/mcp"
)

func postRPC(t *testing.T, h http.Handler, body, protocol, origin string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer local:org1:alice:employee")
	req.Header.Set("Content-Type", "application/json")
	if protocol != "" {
		req.Header.Set("MCP-Protocol-Version", protocol)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestInitializeNegotiatesLatestSupportedMCPVersion(t *testing.T) {
	srv := mcp.NewWithPRM(nil, mcp.PRMConfig{})
	rr := postRPC(t, srv.Handler(), `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`, "", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var got struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Result.ProtocolVersion != "2025-11-25" {
		t.Fatalf("protocolVersion=%q", got.Result.ProtocolVersion)
	}
	if rr.Header().Get("MCP-Protocol-Version") != "2025-11-25" {
		t.Fatalf("response protocol header=%q", rr.Header().Get("MCP-Protocol-Version"))
	}
}

func TestUnsupportedProtocolHeaderIsRejected(t *testing.T) {
	srv := mcp.NewWithPRM(nil, mcp.PRMConfig{})
	rr := postRPC(t, srv.Handler(), `{"jsonrpc":"2.0","id":1,"method":"ping"}`, "2099-01-01", "")
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestPingReturnsEmptyObject(t *testing.T) {
	srv := mcp.NewWithPRM(nil, mcp.PRMConfig{})
	rr := postRPC(t, srv.Handler(), `{"jsonrpc":"2.0","id":1,"method":"ping"}`, "2025-11-25", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var got struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Result == nil || len(got.Result) != 0 {
		t.Fatalf("ping result=%#v", got.Result)
	}
}

func TestInitializedNotificationHasAcceptedWithoutBody(t *testing.T) {
	srv := mcp.NewWithPRM(nil, mcp.PRMConfig{})
	rr := postRPC(t, srv.Handler(), `{"jsonrpc":"2.0","method":"notifications/initialized"}`, "2025-11-25", "")
	if rr.Code != http.StatusAccepted || rr.Body.Len() != 0 {
		t.Fatalf("status=%d body=%q", rr.Code, rr.Body.String())
	}
}

func TestMCPPreflightAllowsOnlyConfiguredOrigin(t *testing.T) {
	t.Setenv("MCP_ALLOWED_ORIGINS", "https://ide.example")
	srv := mcp.NewWithPRM(nil, mcp.PRMConfig{AllowedOrigins: []string{"https://ide.example"}})
	req := httptest.NewRequest(http.MethodOptions, "/mcp", nil)
	req.Header.Set("Origin", "https://ide.example")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "authorization,content-type,mcp-protocol-version")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	if rr.Header().Get("Access-Control-Allow-Origin") != "https://ide.example" {
		t.Fatalf("allow-origin=%q", rr.Header().Get("Access-Control-Allow-Origin"))
	}
	if rr.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatal("bearer-token CORS must not allow ambient credentials")
	}
}

func TestMCPRejectsUnconfiguredBrowserOrigin(t *testing.T) {
	t.Setenv("MCP_ALLOWED_ORIGINS", "https://ide.example")
	srv := mcp.NewWithPRM(nil, mcp.PRMConfig{AllowedOrigins: []string{"https://ide.example"}})
	rr := postRPC(t, srv.Handler(), `{"jsonrpc":"2.0","id":1,"method":"ping"}`, "", "https://evil.example")
	if rr.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestMCPGetReturnsMethodNotAllowedForJSONOnlyTransport(t *testing.T) {
	srv := mcp.NewWithPRM(nil, mcp.PRMConfig{})
	req := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestToolDescriptorsMarkRetrievalReadOnlyAndAccessRequestAsWrite(t *testing.T) {
	for _, descriptor := range mcp.ToolDescriptors() {
		annotations, ok := descriptor["annotations"].(map[string]any)
		if !ok {
			t.Fatalf("tool %q has no annotations", descriptor["name"])
		}
		want := descriptor["name"] != "context.request_access"
		if annotations["readOnlyHint"] != want {
			t.Fatalf("tool %q readOnlyHint=%v want %v", descriptor["name"], annotations["readOnlyHint"], want)
		}
		if descriptor["title"] == "" || descriptor["outputSchema"] == nil {
			t.Fatalf("tool %q missing title/outputSchema", descriptor["name"])
		}
	}
}
