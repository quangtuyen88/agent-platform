package credentials

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/agent-platform/agent-platform/internal/audit"
	"github.com/agent-platform/agent-platform/internal/githubapp"
)

func TestInstallationTokenIsScopedAndNotAudited(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var sawRepo bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/app/installations/42/access_tokens") {
			http.NotFound(w, r)
			return
		}
		var body struct {
			Repositories []string `json:"repositories"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		sawRepo = len(body.Repositories) == 1 && body.Repositories[0] == "acme/app"
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"token":      "ghs_install_only",
			"expires_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
		})
	}))
	defer srv.Close()
	resolver := &Resolver{Broker: &githubapp.Broker{AppID: 1, PrivateKey: key, APIBase: srv.URL}}
	resolved, err := resolver.Resolve(context.Background(), "github-installation-token", "installation:42:acme/app")
	if err != nil {
		t.Fatal(err)
	}
	if !sawRepo || resolved.Headers["Authorization"] != "Bearer ghs_install_only" {
		t.Fatal(sawRepo, resolved.Headers)
	}
	raw, _ := json.Marshal(audit.Sanitize(resolved.Audit))
	if strings.Contains(string(raw), "ghs_install_only") {
		t.Fatal(string(raw))
	}
	if _, err := resolver.Resolve(context.Background(), "github-installation-token", "ghs_raw_token"); err == nil {
		t.Fatal("raw token ref accepted")
	}
}
