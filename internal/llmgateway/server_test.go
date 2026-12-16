package llmgateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agent-platform/agent-platform/internal/policy"
)

func testPolicy(t *testing.T) *policy.Set {
	t.Helper()
	set, err := policy.Parse([]byte(`
classes:
  - {id: internal, rank: 10, description: i, enabled: true, tools: [github], viewers: group:all-employees, egress_policy: internal-default, model_route: external-approved, allowed_models: [claude-sonnet]}
  - {id: confidential, rank: 20, description: c, enabled: true, tools: [github], viewers: group:confidential-cleared, egress_policy: confidential-minimal, model_route: local, allowed_models: [vllm, sglang]}
`), []byte("policies: {internal-default: [], confidential-minimal: []}\n"))
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func TestConfidentialRoutesToLocalAndBlocksExternal(t *testing.T) {
	srv := &Server{Policy: testPolicy(t), LocalMode: "mock", MaskInternal: true}
	req := httptest.NewRequest(http.MethodPost, "/internal/llm/authorize", strings.NewReader(`{"info_class":"confidential","model":"vllm"}`))
	res := httptest.NewRecorder()
	srv.ServeHTTP(res, req)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"route":"local"`) {
		t.Fatal(res.Body.String())
	}
	denied := httptest.NewRequest(http.MethodPost, "/internal/llm/authorize", strings.NewReader(`{"info_class":"confidential","model":"claude-sonnet"}`))
	deniedRes := httptest.NewRecorder()
	srv.ServeHTTP(deniedRes, denied)
	if deniedRes.Code != http.StatusForbidden {
		t.Fatal(deniedRes.Body.String())
	}
	okReq := httptest.NewRequest(http.MethodPost, "/internal/llm/authorize", strings.NewReader(`{"info_class":"internal","model":"claude-sonnet"}`))
	okRes := httptest.NewRecorder()
	srv.ServeHTTP(okRes, okReq)
	if okRes.Code != http.StatusOK || !strings.Contains(okRes.Body.String(), "external-approved") {
		t.Fatal(okRes.Body.String())
	}
}

func TestPIIIsMaskedBeforeTheExternalRouteAndRestored(t *testing.T) {
	srv := &Server{Policy: testPolicy(t), LocalMode: "mock", MaskInternal: true}
	body := `{"info_class":"internal","model":"claude-sonnet","prompt":"email ada@example.com"}`
	req := httptest.NewRequest(http.MethodPost, "/internal/llm/complete", strings.NewReader(body))
	res := httptest.NewRecorder()
	srv.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatal(res.Body.String())
	}
	if strings.Contains(srv.lastPrompt, "ada@example.com") {
		t.Fatal("upstream saw the email")
	}
	if !strings.Contains(res.Body.String(), "ada@example.com") {
		t.Fatal(res.Body.String())
	}
	local := httptest.NewRequest(http.MethodPost, "/internal/llm/complete", strings.NewReader(`{"info_class":"confidential","model":"vllm","prompt":"payroll ada@example.com"}`))
	localRes := httptest.NewRecorder()
	srv.ServeHTTP(localRes, local)
	if localRes.Code != http.StatusOK || !strings.Contains(localRes.Body.String(), `"route":"local"`) {
		t.Fatal(localRes.Body.String())
	}
	if srv.externalHits != 1 {
		t.Fatalf("external hits %d", srv.externalHits)
	}
	if !strings.Contains(localRes.Body.String(), "ada@example.com") {
		t.Fatal("in-VPC route should keep the original prompt")
	}
	metrics := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	metricsRes := httptest.NewRecorder()
	srv.ServeHTTP(metricsRes, metrics)
	if metricsRes.Code != http.StatusOK || !strings.Contains(metricsRes.Body.String(), "agent_platform_llm_tokens_total") {
		t.Fatal(metricsRes.Body.String())
	}
}
