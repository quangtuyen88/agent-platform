// Package launcher is the HTTP API the Temporal worker uses to create Sandboxes.
package launcher

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/agent-platform/agent-platform/internal/policy"
	"github.com/agent-platform/agent-platform/internal/profiles"
	"github.com/agent-platform/agent-platform/internal/sandbox"
)

// CreateRequest is the only input the worker may send. There is no env map:
// the launcher builds the pod environment itself.
type CreateRequest struct {
	SessionID        string            `json:"sessionId"`
	Namespace        string            `json:"namespace"`
	Repo             string            `json:"repo"`
	Task             string            `json:"task"`
	InfoClass        string            `json:"infoClass"`
	EnvProfile       string            `json:"envProfile"`
	Image            string            `json:"image"`
	Runtime          string            `json:"runtime"`
	RuntimeClassName string            `json:"runtimeClassName"`
	TTLSeconds       int               `json:"ttlSeconds"`
	ProxyServiceDNS  string            `json:"proxyServiceDns"`
	Relay            string            `json:"relay"`
	Resources        sandbox.Resources `json:"resources"`
}

// Applier creates and deletes Sandbox objects.
type Applier interface {
	Apply(obj map[string]any) error
	Delete(namespace, name string) error
}

// Server serves the launcher API.
type Server struct {
	Applier       Applier
	InternalToken string
	Defaults      CreateRequest
}

// ServeHTTP routes create and delete.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/healthz" {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
		return
	}
	if s.InternalToken != "" && r.Header.Get("Authorization") != "Bearer "+s.InternalToken {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/sandboxes":
		s.create(w, r)
	case r.Method == http.MethodDelete && len(r.URL.Path) > len("/v1/sandboxes/"):
		s.delete(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if err := RejectEnv(raw); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var body CreateRequest
	if err := json.Unmarshal(raw, &body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if body.EnvProfile != "" {
		profile, err := profiles.Select(body.EnvProfile)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		body.Image = profile.Image
		body.RuntimeClassName = profile.RuntimeClass
		body.TTLSeconds = profile.TTLSeconds
		body.Resources = sandbox.Resources{CPU: profile.CPU, Memory: profile.Memory, EphemeralStorage: profile.Ephemeral}
	}
	req := body.asSandbox(s.Defaults)
	obj, raw, err := sandbox.Build(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if s.Applier != nil {
		if err := s.Applier.Apply(obj); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"name":      sandbox.Name(req.SessionID),
		"namespace": req.Namespace,
		"yaml":      string(raw),
	})
}

func (s *Server) delete(w http.ResponseWriter, r *http.Request) {
	// /v1/sandboxes/{namespace}/{name}
	rest := r.URL.Path[len("/v1/sandboxes/"):]
	ns, name, ok := split2(rest)
	if !ok {
		http.Error(w, "path must be /v1/sandboxes/{namespace}/{name}", http.StatusBadRequest)
		return
	}
	if s.Applier != nil {
		if err := s.Applier.Delete(ns, name); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c CreateRequest) asSandbox(defaults CreateRequest) sandbox.Request {
	if c.Namespace == "" {
		c.Namespace = defaults.Namespace
	}
	if c.Image == "" {
		c.Image = defaults.Image
	}
	if c.Runtime == "" {
		c.Runtime = defaults.Runtime
	}
	if c.RuntimeClassName == "" {
		c.RuntimeClassName = defaults.RuntimeClassName
	}
	if c.Relay == "" {
		c.Relay = defaults.Relay
	}
	if c.ProxyServiceDNS == "" {
		c.ProxyServiceDNS = defaults.ProxyServiceDNS
	}
	if c.InfoClass == "" {
		c.InfoClass = "internal"
	}
	ttl := time.Duration(c.TTLSeconds) * time.Second
	if c.TTLSeconds == 0 {
		ttl = time.Duration(defaults.TTLSeconds) * time.Second
	}
	res := c.Resources
	if res.CPU == "" {
		res.CPU = defaults.Resources.CPU
	}
	if res.Memory == "" {
		res.Memory = defaults.Resources.Memory
	}
	if res.EphemeralStorage == "" {
		res.EphemeralStorage = defaults.Resources.EphemeralStorage
	}
	return sandbox.Request{
		SessionID:        c.SessionID,
		Namespace:        c.Namespace,
		Repo:             c.Repo,
		Task:             c.Task,
		InfoClass:        c.InfoClass,
		Image:            c.Image,
		Runtime:          c.Runtime,
		RuntimeClassName: c.RuntimeClassName,
		TTL:              ttl,
		ProxyServiceDNS:  c.ProxyServiceDNS,
		Relay:            c.Relay,
		Resources:        res,
	}
}

// RejectEnv reports whether a raw body contains an env field.
func RejectEnv(raw []byte) error {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return err
	}
	if _, ok := probe["env"]; ok {
		return errors.New("env injection is not accepted")
	}
	if !policy.Phase1Allows(jsonString(probe["infoClass"])) && len(probe["infoClass"]) > 0 {
		return errors.New(policy.ClassGuidance(jsonString(probe["infoClass"])))
	}
	return nil
}

func jsonString(raw json.RawMessage) string {
	var s string
	_ = json.Unmarshal(raw, &s)
	return s
}

func split2(rest string) (string, string, bool) {
	for i := 0; i < len(rest); i++ {
		if rest[i] == '/' {
			if i == 0 || i == len(rest)-1 {
				return "", "", false
			}
			return rest[:i], rest[i+1:], true
		}
	}
	return "", "", false
}
