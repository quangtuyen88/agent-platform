// Package llmgateway routes a session to a model and optionally tokenizes PII
// before the prompt leaves the process. It does not hold API keys.
package llmgateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/agent-platform/agent-platform/internal/pii"
	"github.com/agent-platform/agent-platform/internal/policy"
)

// Server is the class-aware model router.
type Server struct {
	Policy        *policy.Set
	InternalToken string
	LocalUpstream string
	MaskInternal  bool
	Mask          pii.Masker
	LocalMode     string
	mu            sync.Mutex
	lastPrompt    string
	usage         []Usage
	externalHits  int
}

// Usage is one metered completion.
type Usage struct {
	SessionID    string `json:"session_id"`
	Model        string `json:"model"`
	Route        string `json:"route"`
	InputTokens  int    `json:"input_tokens"`
	OutputTokens int    `json:"output_tokens"`
}

type authRequest struct {
	SessionID string `json:"session_id"`
	InfoClass string `json:"info_class"`
	Model     string `json:"model"`
}

type authResponse struct {
	Allow    bool   `json:"allow"`
	Route    string `json:"route,omitempty"`
	Model    string `json:"model,omitempty"`
	Guidance string `json:"guidance,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

type completeRequest struct {
	SessionID string `json:"session_id"`
	InfoClass string `json:"info_class"`
	Model     string `json:"model"`
	Prompt    string `json:"prompt"`
}

// ServeHTTP handles authorization, masked completion, and usage.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/healthz":
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	case r.URL.Path == "/internal/llm/authorize" && r.Method == http.MethodPost:
		s.authorize(w, r)
	case r.URL.Path == "/internal/llm/complete" && r.Method == http.MethodPost:
		s.complete(w, r)
	case r.URL.Path == "/internal/llm/last-prompt" && r.Method == http.MethodGet:
		s.mu.Lock()
		prompt := s.lastPrompt
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"prompt": prompt, "external_hits": s.externalHits})
	case r.URL.Path == "/metrics" && r.Method == http.MethodGet:
		s.metrics(w)
	case r.URL.Path == "/internal/usage" && r.Method == http.MethodGet:
		s.mu.Lock()
		items := append([]Usage(nil), s.usage...)
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"usage": items})
	case r.URL.Path == "/v1/chat/completions" && r.Method == http.MethodPost && s.LocalMode == "mock":
		s.mockLocal(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) metrics(w http.ResponseWriter) {
	s.mu.Lock()
	usage := append([]Usage(nil), s.usage...)
	s.mu.Unlock()
	totals := map[string]int{}
	for _, item := range usage {
		route := item.Route
		if route == "" {
			route = "unknown"
		}
		totals[route+"|input"] += item.InputTokens
		totals[route+"|output"] += item.OutputTokens
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	_, _ = fmt.Fprintf(w, "# TYPE agent_platform_llm_tokens_total counter\n")
	for key, value := range totals {
		parts := strings.Split(key, "|")
		_, _ = fmt.Fprintf(w, "agent_platform_llm_tokens_total{route=%q,direction=%q} %d\n", parts[0], parts[1], value)
	}
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	if !s.internalOK(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var body authRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	model := body.Model
	if model == "" {
		class := strings.ToLower(strings.TrimSpace(body.InfoClass))
		if known, ok := s.Policy.Classes[class]; ok && len(known.AllowedModels) > 0 {
			model = known.AllowedModels[0]
		}
	}
	decision := s.Policy.Route(body.InfoClass, model)
	if !decision.Allow {
		writeJSON(w, http.StatusForbidden, authResponse{Allow: false, Reason: decision.Reason, Guidance: decision.Guidance})
		return
	}
	writeJSON(w, http.StatusOK, authResponse{Allow: true, Route: decision.Policy, Model: model, Reason: decision.Reason})
}

func (s *Server) complete(w http.ResponseWriter, r *http.Request) {
	if !s.internalOK(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var body completeRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	model := body.Model
	decision := s.Policy.Route(body.InfoClass, model)
	if !decision.Allow {
		writeJSON(w, http.StatusForbidden, authResponse{Allow: false, Reason: decision.Reason, Guidance: decision.Guidance})
		return
	}
	prompt := body.Prompt
	var vault pii.Vault
	mask := s.Mask
	if mask == nil {
		mask = pii.Local{}
	}
	shouldMask := decision.Policy == "external-approved" && s.MaskInternal
	if shouldMask {
		masked, next, err := mask.Mask(r.Context(), prompt)
		if err != nil {
			http.Error(w, "pii mask failed", http.StatusBadGateway)
			return
		}
		prompt = masked
		vault = next
	}
	upstreamPrompt := prompt
	var output string
	if decision.Policy == "local" {
		if s.LocalMode == "mock" || s.LocalUpstream == "" {
			s.mu.Lock()
			s.lastPrompt = upstreamPrompt
			s.externalHits = s.externalHits
			s.mu.Unlock()
			output = "local-model:" + upstreamPrompt
		} else {
			text, err := s.postUpstream(r.Context(), s.LocalUpstream, upstreamPrompt)
			if err != nil {
				http.Error(w, "local model failed", http.StatusBadGateway)
				return
			}
			s.mu.Lock()
			s.lastPrompt = upstreamPrompt
			s.mu.Unlock()
			output = text
		}
	} else {
		s.mu.Lock()
		s.externalHits++
		s.lastPrompt = upstreamPrompt
		s.mu.Unlock()
		output = "external:" + upstreamPrompt
	}
	if shouldMask {
		output = pii.Restore(output, vault)
	}
	s.mu.Lock()
	s.usage = append(s.usage, Usage{SessionID: body.SessionID, Model: model, Route: decision.Policy, InputTokens: len(body.Prompt) / 4, OutputTokens: len(output) / 4})
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"route": decision.Policy, "model": model, "output": output})
}

func (s *Server) mockLocal(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	s.mu.Lock()
	s.lastPrompt = string(raw)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"model": "vllm", "choices": []any{map[string]any{"message": map[string]string{"content": "ok"}}}})
}

func (s *Server) postUpstream(ctx context.Context, base, prompt string) (string, error) {
	body, _ := json.Marshal(map[string]string{"prompt": prompt})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (s *Server) internalOK(r *http.Request) bool {
	if s.InternalToken == "" {
		return true
	}
	return r.Header.Get("Authorization") == "Bearer "+s.InternalToken
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
