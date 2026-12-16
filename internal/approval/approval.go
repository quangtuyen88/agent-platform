// Package approval stores egress and class-raise requests.
// The agent-written reason is kept for the reviewer and is never an input to the decision.
package approval

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/agent-platform/agent-platform/internal/policy"
	"github.com/google/uuid"
)

// Request is the structured part of an approval. AgentReason is not read by Decide.
type Request struct {
	Kind         string
	SessionID    string
	Host         string
	Port         int
	Method       string
	PathPrefix   string
	CurrentClass string
	TargetClass  string
	AgentReason  string
}

// Approval is one pending or decided request.
type Approval struct {
	ID           string    `json:"id"`
	Kind         string    `json:"kind"`
	SessionID    string    `json:"session_id"`
	Host         string    `json:"host"`
	Port         int       `json:"port"`
	Method       string    `json:"method"`
	PathPrefix   string    `json:"path_prefix"`
	CurrentClass string    `json:"current_class"`
	TargetClass  string    `json:"target_class"`
	AgentReason  string    `json:"agent_reason"`
	Status       string    `json:"status"`
	DecidedBy    string    `json:"decided_by"`
	Generation   int       `json:"generation"`
	CreatedAt    time.Time `json:"created_at"`
}

// Grant is a session-scoped allowlist entry created by an approval.
type Grant struct {
	Host       string
	Port       int
	Method     string
	PathPrefix string
}

// Book is the in-memory approval and grant store used by the proxy.
type Book struct {
	mu         sync.Mutex
	items      map[string]*Approval
	grants     map[string][]Grant
	class      map[string]string
	generation map[string]int
	policy     *policy.Set
}

// NewBook returns an empty book. policy may be nil in tests that only check grants.
func NewBook(set *policy.Set) *Book {
	return &Book{
		items:      map[string]*Approval{},
		grants:     map[string][]Grant{},
		class:      map[string]string{},
		generation: map[string]int{},
		policy:     set,
	}
}

// Open records a pending request. Two requests that differ only in AgentReason
// get the same structured status: pending. The reason is stored and not scored.
func (b *Book) Open(req Request) (*Approval, error) {
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind != "egress" && kind != "class_raise" {
		return nil, fmt.Errorf("kind must be egress or class_raise")
	}
	if strings.TrimSpace(req.SessionID) == "" {
		return nil, fmt.Errorf("session id is required")
	}
	if kind == "egress" && (strings.TrimSpace(req.Host) == "" || req.Port <= 0) {
		return nil, fmt.Errorf("egress requests need host and port")
	}
	item := &Approval{
		ID:           uuid.NewString(),
		Kind:         kind,
		SessionID:    req.SessionID,
		Host:         strings.ToLower(strings.TrimSpace(req.Host)),
		Port:         req.Port,
		Method:       strings.ToUpper(strings.TrimSpace(req.Method)),
		PathPrefix:   req.PathPrefix,
		CurrentClass: strings.ToLower(strings.TrimSpace(req.CurrentClass)),
		TargetClass:  strings.ToLower(strings.TrimSpace(req.TargetClass)),
		AgentReason:  req.AgentReason,
		Status:       "pending",
		CreatedAt:    time.Now().UTC(),
	}
	if item.PathPrefix == "" {
		item.PathPrefix = "/"
	}
	if item.Method == "" {
		item.Method = "GET"
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.items[item.ID] = item
	return clone(item), nil
}

// RiskStatus is the structured decision before a human acts.
// It deliberately does not accept an agent reason.
func RiskStatus(kind, host string, port int) string {
	if kind != "egress" && kind != "class_raise" {
		return "invalid"
	}
	if kind == "egress" && (host == "" || port <= 0) {
		return "invalid"
	}
	return "pending"
}

// Decide applies a human decision. Approved egress adds a grant. Approved
// class_raise only moves to a higher rank and bumps the connection generation.
func (b *Book) Decide(id, status, decidedBy string) (*Approval, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	if status != "approved" && status != "denied" {
		return nil, fmt.Errorf("status must be approved or denied")
	}
	if strings.TrimSpace(decidedBy) == "" {
		return nil, fmt.Errorf("decided_by is required")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	item, ok := b.items[id]
	if !ok {
		return nil, fmt.Errorf("approval not found")
	}
	if item.Status != "pending" {
		return nil, fmt.Errorf("approval is already %s", item.Status)
	}
	if status == "denied" {
		item.Status = "denied"
		item.DecidedBy = decidedBy
		return clone(item), nil
	}
	if item.Kind == "class_raise" {
		if b.policy == nil {
			return nil, fmt.Errorf("class policy is not loaded")
		}
		current := item.CurrentClass
		if current == "" {
			current = b.class[item.SessionID]
		}
		if current == "" {
			current = "internal"
		}
		if err := b.policy.Raise(current, item.TargetClass); err != nil {
			return nil, err
		}
		b.class[item.SessionID] = item.TargetClass
		b.generation[item.SessionID]++
		item.Generation = b.generation[item.SessionID]
		item.CurrentClass = item.TargetClass
	} else {
		if item.CurrentClass == "confidential" && (item.Host == "api.anthropic.com" || item.Host == "api.openai.com") {
			return nil, fmt.Errorf("confidential sessions cannot be granted an external model host")
		}
		b.grants[item.SessionID] = append(b.grants[item.SessionID], Grant{
			Host: item.Host, Port: item.Port, Method: item.Method, PathPrefix: item.PathPrefix,
		})
	}
	item.Status = "approved"
	item.DecidedBy = decidedBy
	return clone(item), nil
}

// Allows reports whether a session grant covers this call.
func (b *Book) Allows(sessionID, host, method, path string, port int) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	host = strings.ToLower(host)
	method = strings.ToUpper(method)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	for _, grant := range b.grants[sessionID] {
		if !strings.EqualFold(grant.Host, host) || grant.Port != port || !strings.EqualFold(grant.Method, method) {
			continue
		}
		prefix := grant.PathPrefix
		if prefix == "" {
			prefix = "/"
		}
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// Generation is the connection generation. It increases on class raise so
// callers can drop pooled connections.
func (b *Book) Generation(sessionID string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.generation[sessionID]
}

// Class is the session class after any approved raise.
func (b *Book) Class(sessionID, fallback string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if class := b.class[sessionID]; class != "" {
		return class
	}
	return fallback
}

func clone(item *Approval) *Approval {
	copy := *item
	return &copy
}
