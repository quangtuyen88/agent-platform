package egress

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agent-platform/agent-platform/internal/audit"
	"github.com/agent-platform/agent-platform/internal/credentials"
	"github.com/agent-platform/agent-platform/internal/policy"
)

const sessionID = "11111111-1111-4111-8111-111111111111"

func testPolicy(t *testing.T) *policy.Set {
	t.Helper()
	set, err := policy.Parse([]byte(`
classes:
  - {id: internal, rank: 10, description: internal, enabled: true, tools: [github], viewers: group:all-employees, egress_policy: internal-default, model_route: external-approved, allowed_models: [claude-sonnet]}
  - {id: confidential, rank: 20, description: confidential, enabled: false, tools: [github], viewers: group:confidential-cleared, egress_policy: confidential-minimal, model_route: local, allowed_models: []}
`), []byte(`
policies:
  internal-default:
    - {host: api.github.com, port: 443, methods: [GET, POST], path_prefix: /repos/}
    - {host: api.anthropic.com, port: 443, methods: [POST], path_prefix: /v1/}
  confidential-minimal: []
`))
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func TestDeniesUnknownHostAndStripsClientToken(t *testing.T) {
	var gotAuth, gotClient string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotClient = r.Header.Get("X-Client-Marker")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"number":7,"html_url":"https://github.com/acme/app/pull/7"}`))
	}))
	defer upstream.Close()
	mem := audit.NewMemory()
	proxy := New(Config{
		Policy:         testPolicy(t),
		Resolver:       &credentials.Resolver{MockGitHubToken: "ghu_proxy_only"},
		Audit:          mem,
		GitHubUpstream: upstream.URL,
		Standalone:     true,
		InternalToken:  "dev-only-not-a-secret",
	})

	denyReq := httptest.NewRequest(http.MethodGet, "/deny-probe?host=evil.example.com", nil)
	denyReq.Header.Set("X-Session-Id", sessionID)
	denyRes := httptest.NewRecorder()
	proxy.ServeHTTP(denyRes, denyReq)
	if denyRes.Code != http.StatusForbidden {
		t.Fatalf("deny status %d %s", denyRes.Code, denyRes.Body.String())
	}
	if !strings.Contains(denyRes.Body.String(), "guidance") {
		t.Fatal(denyRes.Body.String())
	}

	prReq := httptest.NewRequest(http.MethodPost, "/github/repos/acme/app/pulls", strings.NewReader(`{"title":"t","head":"agent/s","base":"main"}`))
	prReq.Header.Set("X-Session-Id", sessionID)
	prReq.Header.Set("Authorization", "Bearer stolen-from-sandbox")
	prReq.Header.Set("X-Client-Marker", "should-not-forward")
	prRes := httptest.NewRecorder()
	proxy.ServeHTTP(prRes, prReq)
	if prRes.Code != http.StatusCreated {
		t.Fatalf("pr status %d %s", prRes.Code, prRes.Body.String())
	}
	if gotAuth != "Bearer ghu_proxy_only" {
		t.Fatalf("upstream auth %q", gotAuth)
	}
	if gotClient != "" {
		t.Fatal("client marker forwarded")
	}
	if strings.Contains(prRes.Body.String(), "ghu_proxy_only") || strings.Contains(prRes.Body.String(), "stolen") {
		t.Fatal("token leaked to sandbox response")
	}
	raw, _ := json.Marshal(mem.Events())
	if strings.Contains(string(raw), "ghu_proxy_only") || strings.Contains(string(raw), "stolen") {
		t.Fatalf("audit leaked credentials: %s", raw)
	}
	artReq := httptest.NewRequest(http.MethodGet, "/internal/artifacts?session_id="+sessionID, nil)
	artReq.Header.Set("Authorization", "Bearer dev-only-not-a-secret")
	artRes := httptest.NewRecorder()
	proxy.ServeHTTP(artRes, artReq)
	if artRes.Code != http.StatusOK || !strings.Contains(artRes.Body.String(), "/pull/7") {
		t.Fatal(artRes.Body.String())
	}
}

func TestGitHubPathOutsideReposDenied(t *testing.T) {
	proxy := New(Config{Policy: testPolicy(t), Resolver: &credentials.Resolver{MockGitHubToken: "ghu_proxy_only"}, GitHubUpstream: "http://example.invalid", Standalone: true})
	req := httptest.NewRequest(http.MethodGet, "/github/user", nil)
	req.Header.Set("X-Session-Id", sessionID)
	res := httptest.NewRecorder()
	proxy.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatalf("status %d", res.Code)
	}
}

func TestAnthropicInjectsKeyFromStore(t *testing.T) {
	var gotKey string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("x-api-key")
		if r.Header.Get("x-api-key") == "placeholder" {
			t.Fatal("placeholder forwarded")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"id":"msg"}`)
	}))
	defer upstream.Close()
	proxy := New(Config{
		Policy:            testPolicy(t),
		Resolver:          &credentials.Resolver{MockAnthropicKey: "sk-ant-from-proxy"},
		AnthropicUpstream: upstream.URL,
		Standalone:        true,
	})
	req := httptest.NewRequest(http.MethodPost, "/llm/anthropic/v1/messages", strings.NewReader(`{"messages":[]}`))
	req.Header.Set("X-Session-Id", sessionID)
	req.Header.Set("x-api-key", "placeholder")
	res := httptest.NewRecorder()
	proxy.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatal(res.Body.String())
	}
	if gotKey != "sk-ant-from-proxy" {
		t.Fatalf("key %q", gotKey)
	}
	if strings.Contains(res.Body.String(), "sk-ant-") {
		t.Fatal("key echoed")
	}
}
