package llmgateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agent-platform/agent-platform/internal/policy"
)

func TestConfidentialRouteDenied(t *testing.T) {
	set, err := policy.Parse([]byte(`
classes:
  - {id: internal, rank: 10, description: i, enabled: true, tools: [github], viewers: group:all-employees, egress_policy: internal-default, model_route: external-approved, allowed_models: [claude-sonnet]}
  - {id: confidential, rank: 20, description: c, enabled: true, tools: [github], viewers: group:confidential-cleared, egress_policy: confidential-minimal, model_route: local, allowed_models: [local-model]}
`), []byte("policies: {internal-default: [], confidential-minimal: []}\n"))
	if err != nil {
		t.Fatal(err)
	}
	srv := &Server{Policy: set}
	req := httptest.NewRequest(http.MethodPost, "/internal/llm/authorize", strings.NewReader(`{"info_class":"confidential","model":"local-model"}`))
	res := httptest.NewRecorder()
	srv.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatal(res.Body.String())
	}
	okReq := httptest.NewRequest(http.MethodPost, "/internal/llm/authorize", strings.NewReader(`{"info_class":"internal","model":"claude-sonnet"}`))
	okRes := httptest.NewRecorder()
	srv.ServeHTTP(okRes, okReq)
	if okRes.Code != http.StatusOK || !strings.Contains(okRes.Body.String(), "external-approved") {
		t.Fatal(okRes.Body.String())
	}
}
