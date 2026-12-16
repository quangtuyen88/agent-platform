package credentials

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/agent-platform/agent-platform/internal/audit"
	"github.com/agent-platform/agent-platform/internal/githubapp"
	"github.com/agent-platform/agent-platform/internal/secrets"
)

func TestUserTokenResolveDoesNotLeakIntoAudit(t *testing.T) {
	srv := githubappServer(t)
	resolver := &Resolver{
		Store: secrets.Map{Values: map[string]string{"aws:users/ada/github-refresh": "ghr_refresh_value"}},
		Broker: &githubapp.Broker{
			ClientID:     "Iv1.test",
			ClientSecret: "client-secret",
			TokenURL:     srv + "/login/oauth/access_token",
		},
	}
	resolved, err := resolver.Resolve(context.Background(), "github-user-token", "aws:users/ada/github-refresh")
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Headers["Authorization"] != "Bearer ghu_minted" {
		t.Fatalf("header %v", resolved.Headers["Authorization"])
	}
	cleaned := audit.Sanitize(resolved.Audit)
	raw, _ := json.Marshal(cleaned)
	if string(raw) == "" || containsToken(string(raw)) {
		t.Fatalf("audit leaked: %s", raw)
	}
	if cleaned["secret_ref"] != "aws:users/ada/github-refresh" {
		t.Fatal("secret ref should be recorded; it is not the secret")
	}
}

func TestMockGitHubTokenStaysOutOfAudit(t *testing.T) {
	resolver := &Resolver{MockGitHubToken: "ghu_proxy_only"}
	resolved, err := resolver.Resolve(context.Background(), "mock-github", "")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(audit.Sanitize(resolved.Audit))
	if containsToken(string(raw)) {
		t.Fatal(string(raw))
	}
}

func containsToken(raw string) bool {
	return len(raw) > 0 && (contains(raw, "ghu_") || contains(raw, "ghr_"))
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && (s == sub || len(s) > 0 && (indexOf(s, sub) >= 0)))
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
