// Package credentials resolves upstream headers inside the egress proxy.
// Resolved header values must never be written to audit logs or pod specs.
package credentials

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/agent-platform/agent-platform/internal/githubapp"
	"github.com/agent-platform/agent-platform/internal/secrets"
)

// Resolved is the header set for one upstream call, plus a secret-free audit map.
type Resolved struct {
	Headers map[string]string
	TTL     time.Duration
	Audit   map[string]any
}

// Resolver mints or loads credentials for a logical host.
type Resolver struct {
	Store            secrets.Store
	Broker           *githubapp.Broker
	MockGitHubToken  string
	MockAnthropicKey string
}

// Resolve returns headers for scheme. secretRef is a pointer such as
// "aws:agent-platform/anthropic-api-key", never the secret itself.
func (r *Resolver) Resolve(ctx context.Context, scheme, secretRef string) (Resolved, error) {
	switch scheme {
	case "mock-github":
		if r.MockGitHubToken == "" {
			return Resolved{}, fmt.Errorf("mock github token is not configured on the proxy")
		}
		return Resolved{
			Headers: map[string]string{
				"Authorization": "Bearer " + r.MockGitHubToken,
				"Accept":        "application/vnd.github+json",
			},
			TTL:   15 * time.Minute,
			Audit: map[string]any{"scheme": scheme, "ttl_seconds": 900},
		}, nil
	case "github-user-token":
		if r.Broker == nil || r.Store == nil {
			return Resolved{}, fmt.Errorf("github user-token broker is not configured")
		}
		refresh, err := r.Store.Get(ctx, secretRef)
		if err != nil {
			return Resolved{}, err
		}
		tok, err := r.Broker.RefreshUserToken(ctx, refresh)
		if err != nil {
			return Resolved{}, err
		}
		return Resolved{
			Headers: map[string]string{
				"Authorization": "Bearer " + tok.AccessToken,
				"Accept":        "application/vnd.github+json",
				"User-Agent":    "agent-platform-egress",
			},
			TTL:   tok.TTL,
			Audit: map[string]any{"scheme": scheme, "ttl_seconds": int(tok.TTL.Seconds()), "secret_ref": secretRef},
		}, nil
	case "anthropic-api-key":
		if r.Store == nil {
			return Resolved{}, fmt.Errorf("secret store is not configured")
		}
		key, err := r.Store.Get(ctx, secretRef)
		if err != nil {
			return Resolved{}, err
		}
		if key == "" {
			return Resolved{}, fmt.Errorf("anthropic key is empty")
		}
		return Resolved{
			Headers: map[string]string{
				"x-api-key":         key,
				"anthropic-version": "2023-06-01",
			},
			TTL:   time.Hour,
			Audit: map[string]any{"scheme": scheme, "ttl_seconds": 3600, "secret_ref": secretRef},
		}, nil
	case "github-installation-token":
		if r.Broker == nil {
			return Resolved{}, fmt.Errorf("github installation broker is not configured")
		}
		installationID, repos, err := parseInstallationRef(secretRef)
		if err != nil {
			return Resolved{}, err
		}
		tok, err := r.Broker.InstallationToken(ctx, installationID, repos)
		if err != nil {
			return Resolved{}, err
		}
		return Resolved{
			Headers: map[string]string{
				"Authorization": "Bearer " + tok.AccessToken,
				"Accept":        "application/vnd.github+json",
				"User-Agent":    "agent-platform-egress",
			},
			TTL:   tok.TTL,
			Audit: map[string]any{"scheme": scheme, "ttl_seconds": int(tok.TTL.Seconds()), "secret_ref": secretRef, "principal_kind": "service_account"},
		}, nil
	case "mock-anthropic":
		if r.MockAnthropicKey == "" {
			return Resolved{}, fmt.Errorf("mock anthropic key is not configured")
		}
		return Resolved{
			Headers: map[string]string{"x-api-key": r.MockAnthropicKey, "anthropic-version": "2023-06-01"},
			TTL:     time.Hour,
			Audit:   map[string]any{"scheme": scheme, "ttl_seconds": 3600},
		}, nil
	default:
		return Resolved{}, fmt.Errorf("unknown credential scheme %q", scheme)
	}
}

// parseInstallationRef reads "installation:<id>:<owner/repo>". The value is an
// identifier, not a token.
func parseInstallationRef(secretRef string) (int64, []string, error) {
	parts := strings.Split(secretRef, ":")
	if len(parts) != 3 || parts[0] != "installation" || !strings.Contains(parts[2], "/") {
		return 0, nil, fmt.Errorf("installation ref must be installation:<id>:<owner/repo>")
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || id <= 0 {
		return 0, nil, fmt.Errorf("installation id is invalid")
	}
	return id, []string{parts[2]}, nil
}
