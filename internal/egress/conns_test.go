package egress

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agent-platform/agent-platform/internal/policy"
)

func TestClassRaiseClosesLiveSockets(t *testing.T) {
	left, right := net.Pipe()
	defer right.Close()
	set, err := policy.Parse([]byte(`
classes:
  - {id: internal, rank: 10, description: internal, enabled: true, tools: [github], viewers: group:all-employees, egress_policy: internal-default, model_route: external-approved, allowed_models: [claude-sonnet]}
  - {id: confidential, rank: 20, description: confidential, enabled: true, tools: [github], viewers: group:confidential-cleared, egress_policy: confidential-minimal, model_route: local, allowed_models: [vllm]}
`), []byte(`
policies:
  internal-default: []
  confidential-minimal: []
`))
	if err != nil {
		t.Fatal(err)
	}
	proxy := New(Config{Policy: set, Standalone: true, InternalToken: "dev-only-not-a-secret"})
	tracked := proxy.cfg.Conns.Track(sessionID, left)
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, right)
		close(done)
	}()
	open := httptest.NewRequest(http.MethodPost, "/internal/egress-requests", strings.NewReader(`{"kind":"class_raise","session_id":"`+sessionID+`","current_class":"internal","target_class":"confidential","agent_reason":"payroll"}`))
	open.Header.Set("Authorization", "Bearer dev-only-not-a-secret")
	openRes := httptest.NewRecorder()
	proxy.ServeHTTP(openRes, open)
	if openRes.Code != http.StatusCreated {
		t.Fatal(openRes.Body.String())
	}
	id := between(openRes.Body.String(), `"id":"`, `"`)
	decide := httptest.NewRequest(http.MethodPost, "/internal/approvals/"+id+"/decision", strings.NewReader(`{"status":"approved","decided_by":"ada"}`))
	decide.Header.Set("Authorization", "Bearer dev-only-not-a-secret")
	decideRes := httptest.NewRecorder()
	proxy.ServeHTTP(decideRes, decide)
	if decideRes.Code != http.StatusOK {
		t.Fatal(decideRes.Body.String())
	}
	if _, err := tracked.Write([]byte("x")); err == nil {
		t.Fatal("write on a closed socket succeeded")
	}
	<-done
}
