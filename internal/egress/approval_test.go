package egress

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestApprovalOpensADeniedHost(t *testing.T) {
	proxy := New(Config{
		Policy:        testPolicy(t),
		Resolver:      nil,
		Standalone:    true,
		InternalToken: "dev-only-not-a-secret",
	})
	probe := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/deny-probe?host=hooks.example.com", nil)
		req.Header.Set("X-Session-Id", sessionID)
		res := httptest.NewRecorder()
		proxy.ServeHTTP(res, req)
		return res
	}
	first := probe()
	if first.Code != http.StatusForbidden || !strings.Contains(first.Body.String(), "request_egress") {
		t.Fatal(first.Body.String())
	}
	open := httptest.NewRequest(http.MethodPost, "/internal/egress-requests", strings.NewReader(`{"session_id":"`+sessionID+`","host":"hooks.example.com","port":443,"method":"GET","path_prefix":"/","agent_reason":"trust me"}`))
	open.Header.Set("Authorization", "Bearer dev-only-not-a-secret")
	openRes := httptest.NewRecorder()
	proxy.ServeHTTP(openRes, open)
	if openRes.Code != http.StatusCreated || !strings.Contains(openRes.Body.String(), `"status":"pending"`) {
		t.Fatal(openRes.Body.String())
	}
	id := between(openRes.Body.String(), `"ID":"`, `"`)
	if id == "" {
		id = between(openRes.Body.String(), `"id":"`, `"`)
	}
	if id == "" {
		t.Fatal(openRes.Body.String())
	}
	decide := httptest.NewRequest(http.MethodPost, "/internal/approvals/"+id+"/decision", strings.NewReader(`{"status":"approved","decided_by":"ada"}`))
	decide.Header.Set("Authorization", "Bearer dev-only-not-a-secret")
	decideRes := httptest.NewRecorder()
	proxy.ServeHTTP(decideRes, decide)
	if decideRes.Code != http.StatusOK {
		t.Fatal(decideRes.Body.String())
	}
	second := probe()
	if second.Code != http.StatusOK {
		t.Fatal(second.Code, second.Body.String())
	}
}

func between(text, start, end string) string {
	i := strings.Index(text, start)
	if i < 0 {
		return ""
	}
	rest := text[i+len(start):]
	j := strings.Index(rest, end)
	if j < 0 {
		return ""
	}
	return rest[:j]
}
