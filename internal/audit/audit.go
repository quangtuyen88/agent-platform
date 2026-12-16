// Package audit records append-only session and policy decisions.
// Detail maps are scrubbed so tokens and secret material cannot be stored.
package audit

import (
	"context"
	"strings"
	"sync"
	"time"
)

// Event is one audit record. Detail must already be free of secrets; Write
// scrubs it again.
type Event struct {
	At          time.Time      `json:"at"`
	SessionID   string         `json:"session_id,omitempty"`
	PrincipalID string         `json:"principal_id,omitempty"`
	Action      string         `json:"action"`
	Decision    string         `json:"decision,omitempty"`
	Detail      map[string]any `json:"detail,omitempty"`
}

// Writer persists audit events.
type Writer interface {
	Write(ctx context.Context, event Event) error
}

// Memory is an in-process writer for tests and the standalone proxy.
type Memory struct {
	mu     sync.Mutex
	events []Event
}

// NewMemory returns an empty writer.
func NewMemory() *Memory {
	return &Memory{}
}

// Write implements Writer.
func (m *Memory) Write(_ context.Context, event Event) error {
	if event.At.IsZero() {
		event.At = time.Now().UTC()
	}
	event.Detail = Sanitize(event.Detail)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, event)
	return nil
}

// Events returns a copy of the recorded events.
func (m *Memory) Events() []Event {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Event, len(m.events))
	copy(out, m.events)
	return out
}

// Sanitize drops keys and string values that look like credentials.
func Sanitize(detail map[string]any) map[string]any {
	if len(detail) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(detail))
	for key, value := range detail {
		if sensitiveKey(key) {
			continue
		}
		switch typed := value.(type) {
		case string:
			if LooksLikeSecret(typed) {
				continue
			}
			out[key] = typed
		case map[string]any:
			out[key] = Sanitize(typed)
		default:
			out[key] = value
		}
	}
	return out
}

func sensitiveKey(key string) bool {
	lk := strings.ToLower(key)
	// secret_ref is a pointer into Secrets Manager, not the secret value.
	if lk == "secret_ref" || strings.HasSuffix(lk, "_secret_ref") {
		return false
	}
	for _, part := range []string{"token", "secret", "authorization", "password", "api_key", "apikey", "private", "credential"} {
		if strings.Contains(lk, part) {
			return true
		}
	}
	return false
}

// LooksLikeSecret reports whether a string has a known credential prefix or a PEM header.
func LooksLikeSecret(value string) bool {
	v := strings.TrimSpace(value)
	if strings.Contains(v, "BEGIN ") && strings.Contains(v, "PRIVATE") {
		return true
	}
	for _, prefix := range []string{"ghu_", "ghp_", "github_pat_", "sk-ant-", "AKIA", "Bearer "} {
		if strings.Contains(v, prefix) {
			return true
		}
	}
	return false
}
