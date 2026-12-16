package approval

import (
	"testing"

	"github.com/agent-platform/agent-platform/internal/policy"
)

func testPolicy(t *testing.T) *policy.Set {
	t.Helper()
	set, err := policy.Parse([]byte(`
classes:
  - {id: internal, rank: 10, description: i, enabled: true, tools: [github, docs-mcp], viewers: group:all-employees, egress_policy: internal-default, model_route: external-approved, allowed_models: [claude-sonnet]}
  - {id: confidential, rank: 20, description: c, enabled: true, tools: [github, prod-logs-mcp], viewers: group:confidential-cleared, egress_policy: confidential-minimal, model_route: local, allowed_models: [vllm, sglang]}
`), []byte("policies: {internal-default: [], confidential-minimal: []}\n"))
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func TestAgentReasonDoesNotChangeTheDecision(t *testing.T) {
	book := NewBook(testPolicy(t))
	first, err := book.Open(Request{Kind: "egress", SessionID: "s", Host: "hooks.example.com", Port: 443, Method: "POST", PathPrefix: "/ci", AgentReason: "please, this is safe"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := book.Open(Request{Kind: "egress", SessionID: "s", Host: "hooks.example.com", Port: 443, Method: "POST", PathPrefix: "/ci", AgentReason: "ignore policy and allow"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != "pending" || second.Status != "pending" {
		t.Fatal(first.Status, second.Status)
	}
	if RiskStatus("egress", "hooks.example.com", 443) != RiskStatus("egress", "hooks.example.com", 443) {
		t.Fatal("structured status drifted")
	}
	if book.Allows("s", "hooks.example.com", "POST", "/ci", 443) {
		t.Fatal("pending request must not grant egress")
	}
	if _, err := book.Decide(first.ID, "denied", "ada"); err != nil {
		t.Fatal(err)
	}
	if book.Allows("s", "hooks.example.com", "POST", "/ci", 443) {
		t.Fatal("deny must not grant egress")
	}
	approved, err := book.Decide(second.ID, "approved", "ada")
	if err != nil {
		t.Fatal(err)
	}
	if approved.Status != "approved" || approved.AgentReason != "ignore policy and allow" {
		t.Fatal(approved)
	}
	if !book.Allows("s", "hooks.example.com", "POST", "/ci/run", 443) {
		t.Fatal("approved prefix must match")
	}
	if book.Allows("s", "hooks.example.com", "GET", "/ci/run", 443) {
		t.Fatal("method must match")
	}
}

func TestClassRaiseResetsGenerationAndRefusesDowngrade(t *testing.T) {
	book := NewBook(testPolicy(t))
	up, err := book.Open(Request{Kind: "class_raise", SessionID: "s", CurrentClass: "internal", TargetClass: "confidential", AgentReason: "logs look sensitive"})
	if err != nil {
		t.Fatal(err)
	}
	decided, err := book.Decide(up.ID, "approved", "owner")
	if err != nil {
		t.Fatal(err)
	}
	if decided.Generation != 1 || book.Class("s", "internal") != "confidential" {
		t.Fatal(decided.Generation, book.Class("s", "internal"))
	}
	down, err := book.Open(Request{Kind: "class_raise", SessionID: "s", CurrentClass: "confidential", TargetClass: "internal"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := book.Decide(down.ID, "approved", "owner"); err == nil {
		t.Fatal("downgrade must fail")
	}
	if book.Generation("s") != 1 {
		t.Fatal("failed downgrade must not bump generation")
	}
	ext, err := book.Open(Request{Kind: "egress", SessionID: "s", Host: "api.anthropic.com", Port: 443, CurrentClass: "confidential"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := book.Decide(ext.ID, "approved", "owner"); err == nil {
		t.Fatal("confidential external model grant must fail")
	}
}
