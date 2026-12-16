// Package llmgateway decides the model route for a session.
// It does not hold API keys. The credential proxy injects those.
package llmgateway

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/agent-platform/agent-platform/internal/policy"
)

// Server is the Phase 1 route decider.
type Server struct {
	Policy        *policy.Set
	InternalToken string
}

type request struct {
	SessionID string `json:"session_id"`
	InfoClass string `json:"info_class"`
	Model     string `json:"model"`
}

type response struct {
	Allow    bool   `json:"allow"`
	Route    string `json:"route,omitempty"`
	Model    string `json:"model,omitempty"`
	Guidance string `json:"guidance,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// ServeHTTP handles health and authorization.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/healthz" {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
		return
	}
	if r.URL.Path != "/internal/llm/authorize" || r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if s.InternalToken != "" && r.Header.Get("Authorization") != "Bearer "+s.InternalToken {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var body request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	class := strings.ToLower(strings.TrimSpace(body.InfoClass))
	if !s.Policy.Enabled(class) {
		write(w, http.StatusForbidden, response{
			Allow:    false,
			Reason:   "class_disabled",
			Guidance: policy.ClassGuidance(class),
		})
		return
	}
	known := s.Policy.Classes[class]
	model := body.Model
	if model == "" {
		model = "claude-sonnet"
	}
	allowed := false
	for _, name := range known.AllowedModels {
		if name == model {
			allowed = true
		}
	}
	if !allowed || known.ModelRoute != "external-approved" {
		write(w, http.StatusForbidden, response{Allow: false, Reason: "model_not_allowed", Guidance: "That model is not on the internal route."})
		return
	}
	write(w, http.StatusOK, response{Allow: true, Route: known.ModelRoute, Model: model})
}

func write(w http.ResponseWriter, status int, body response) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
