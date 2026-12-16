// Package egress is the credential proxy. Sandbox traffic arrives here over
// HTTP. The proxy allowlists the logical destination, mints or loads the
// owner's credential, and opens its own connection to the upstream. The
// sandbox never receives that credential.
package egress

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/agent-platform/agent-platform/internal/approval"
	"github.com/agent-platform/agent-platform/internal/audit"
	"github.com/agent-platform/agent-platform/internal/credentials"
	"github.com/agent-platform/agent-platform/internal/policy"
)

const (
	logicalGitHub    = "api.github.com"
	logicalAnthropic = "api.anthropic.com"
	githubPort       = 443
	maxBody          = 2 << 20
)

var (
	sessionIDPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	repoPathPattern  = regexp.MustCompile(`^/repos/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(/[A-Za-z0-9_./-]*)?$`)
)

// Authz is what the control plane returns. SecretRef is not a secret.
type Authz struct {
	Allow       bool   `json:"allow"`
	InfoClass   string `json:"info_class"`
	PrincipalID string `json:"principal_id"`
	Scheme      string `json:"scheme"`
	SecretRef   string `json:"secret_ref"`
	Guidance    string `json:"guidance"`
	Reason      string `json:"reason"`
}

// ControlPlane looks up the session owner and class. It must not return secret values.
type ControlPlane interface {
	Authorize(ctx context.Context, sessionID, host, method, path string, port int) (Authz, error)
}

// Artifact is a pull request the proxy observed on the upstream.
type Artifact struct {
	SessionID      string `json:"session_id"`
	PRURL          string `json:"pr_url"`
	Number         int    `json:"number"`
	UpstreamStatus int    `json:"upstream_status"`
}

// ArtifactStore keeps observed pull requests in memory for the workflow poll.
type ArtifactStore struct {
	mu    sync.Mutex
	items map[string]Artifact
}

// NewArtifactStore returns an empty store.
func NewArtifactStore() *ArtifactStore {
	return &ArtifactStore{items: map[string]Artifact{}}
}

// Put records the latest artifact for a session.
func (s *ArtifactStore) Put(a Artifact) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[a.SessionID] = a
}

// Get returns the artifact and whether it exists.
func (s *ArtifactStore) Get(sessionID string) (Artifact, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.items[sessionID]
	return a, ok
}

// Config wires the proxy.
type Config struct {
	Policy             *policy.Set
	Resolver           *credentials.Resolver
	Audit              audit.Writer
	Control            ControlPlane
	GitHubUpstream     string
	AnthropicUpstream  string
	LLMGatewayURL      string
	LocalModelUpstream string
	InternalToken      string
	Standalone         bool
	HTTP               *http.Client
	Artifacts          *ArtifactStore
	Book               *approval.Book
	Conns              *ConnSet
}

// Proxy is an HTTP handler.
type Proxy struct {
	cfg Config
}

// New builds a proxy. Upstream redirects are not followed, so an injected
// credential cannot be replayed to a different host.
func New(cfg Config) *Proxy {
	if cfg.Audit == nil {
		cfg.Audit = audit.NewMemory()
	}
	if cfg.Artifacts == nil {
		cfg.Artifacts = NewArtifactStore()
	}
	if cfg.Book == nil {
		cfg.Book = approval.NewBook(cfg.Policy)
	}
	if cfg.Conns == nil {
		cfg.Conns = NewConnSet()
	}
	if cfg.HTTP == nil {
		dialer := &net.Dialer{Timeout: 10 * time.Second}
		conns := cfg.Conns
		cfg.HTTP = &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
					conn, err := dialer.DialContext(ctx, network, addr)
					if err != nil {
						return nil, err
					}
					return conns.Track(sessionFrom(ctx), conn), nil
				},
			},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return &Proxy{cfg: cfg}
}

// ServeHTTP routes sandbox calls and internal artifact reads.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/healthz":
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	case r.URL.Path == "/deny-probe":
		p.probe(w, r)
	case r.URL.Path == "/internal/artifacts":
		p.artifacts(w, r)
	case r.URL.Path == "/internal/egress-requests" && r.Method == http.MethodPost:
		p.openApproval(w, r)
	case strings.HasPrefix(r.URL.Path, "/internal/approvals/") && strings.HasSuffix(r.URL.Path, "/decision") && r.Method == http.MethodPost:
		p.decideApproval(w, r)
	case strings.HasPrefix(r.URL.Path, "/github/"):
		rest := strings.TrimPrefix(r.URL.Path, "/github")
		p.forward(w, r, logicalGitHub, githubPort, p.cfg.GitHubUpstream, rest, "mock-github")
	case strings.HasPrefix(r.URL.Path, "/llm/anthropic/"):
		rest := strings.TrimPrefix(r.URL.Path, "/llm/anthropic")
		p.forward(w, r, logicalAnthropic, githubPort, p.cfg.AnthropicUpstream, rest, "mock-anthropic")
	default:
		p.deny(w, r, "", policy.Decision{
			Allow:    false,
			Reason:   "deny_by_default",
			Guidance: "Only /github and /llm/anthropic are routed, and only to allowlisted hosts.",
		})
	}
}

func (p *Proxy) probe(w http.ResponseWriter, r *http.Request) {
	host := r.URL.Query().Get("host")
	sessionID := r.Header.Get("X-Session-Id")
	authz, decision, ok := p.authorize(r.Context(), sessionID, host, http.MethodGet, "/", githubPort)
	if !ok {
		p.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_session"})
		return
	}
	if !decision.Allow || !authz.Allow {
		if decision.Guidance == "" {
			decision.Guidance = authz.Guidance
		}
		if decision.Reason == "" {
			decision.Reason = authz.Reason
		}
		p.deny(w, r, sessionID, decision)
		return
	}
	_ = p.cfg.Audit.Write(r.Context(), audit.Event{
		SessionID: sessionID, PrincipalID: authz.PrincipalID,
		Action: "egress.probe", Decision: "allow",
		Detail: map[string]any{"host": host},
	})
	p.writeJSON(w, http.StatusOK, map[string]any{"allow": true, "host": host})
}

func (p *Proxy) artifacts(w http.ResponseWriter, r *http.Request) {
	if !p.internalOK(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	sessionID := r.URL.Query().Get("session_id")
	artifact, ok := p.cfg.Artifacts.Get(sessionID)
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	p.writeJSON(w, http.StatusOK, artifact)
}

func (p *Proxy) forward(w http.ResponseWriter, r *http.Request, host string, port int, upstream, path, standaloneScheme string) {
	sessionID := r.Header.Get("X-Session-Id")
	if !repoPathPattern.MatchString(path) && host == logicalGitHub {
		p.deny(w, r, sessionID, policy.Decision{Allow: false, Reason: "path_rejected", Guidance: "GitHub paths must stay under /repos/{owner}/{repo}."})
		return
	}
	if host == logicalAnthropic && !strings.HasPrefix(path, "/v1/") {
		p.deny(w, r, sessionID, policy.Decision{Allow: false, Reason: "path_rejected", Guidance: "Anthropic paths must stay under /v1/."})
		return
	}
	authz, decision, ok := p.authorize(r.Context(), sessionID, host, r.Method, path, port)
	if !ok {
		p.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_session"})
		return
	}
	if !decision.Allow || !authz.Allow {
		if decision.Reason == "" {
			decision.Reason = authz.Reason
		}
		if decision.Guidance == "" {
			decision.Guidance = authz.Guidance
		}
		p.deny(w, r, sessionID, decision)
		return
	}
	if host == logicalAnthropic && (p.cfg.LLMGatewayURL != "" || p.cfg.LocalModelUpstream != "") {
		allowed, route, guidance, err := p.askLLM(r.Context(), sessionID, authz.InfoClass, r.Header.Get("X-Model"))
		if err != nil || !allowed {
			if guidance == "" {
				guidance = "Model route denied."
			}
			p.deny(w, r, sessionID, policy.Decision{Allow: false, InfoClass: authz.InfoClass, Reason: "model_route_denied", Guidance: guidance})
			return
		}
		if route == "local" {
			if p.cfg.LocalModelUpstream == "" {
				p.deny(w, r, sessionID, policy.Decision{Allow: false, InfoClass: authz.InfoClass, Reason: "local_model_unconfigured", Guidance: "Confidential traffic has no in-VPC model upstream."})
				return
			}
			upstream = p.cfg.LocalModelUpstream
		}
	}
	scheme := authz.Scheme
	secretRef := authz.SecretRef
	if p.cfg.Standalone {
		scheme = standaloneScheme
	}
	resolved, err := p.cfg.Resolver.Resolve(r.Context(), scheme, secretRef)
	if err != nil {
		_ = p.cfg.Audit.Write(r.Context(), audit.Event{
			SessionID: sessionID, PrincipalID: authz.PrincipalID,
			Action: "credential.resolve", Decision: "error",
			Detail: map[string]any{"host": host, "scheme": scheme, "error": "resolve_failed"},
		})
		p.writeJSON(w, http.StatusBadGateway, map[string]string{"error": "credential_unavailable"})
		return
	}
	_ = p.cfg.Audit.Write(r.Context(), audit.Event{
		SessionID: sessionID, PrincipalID: authz.PrincipalID,
		Action: "credential.resolve", Decision: "injected",
		Detail: resolved.Audit,
	})
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		http.Error(w, "body too large", http.StatusRequestEntityTooLarge)
		return
	}
	target, err := url.Parse(strings.TrimRight(upstream, "/") + path)
	if err != nil {
		http.Error(w, "bad upstream", http.StatusBadGateway)
		return
	}
	target.RawQuery = r.URL.RawQuery
	upReq, err := http.NewRequestWithContext(WithSession(r.Context(), sessionID), r.Method, target.String(), bytes.NewReader(body))
	if err != nil {
		http.Error(w, "bad upstream request", http.StatusBadGateway)
		return
	}
	copySafeHeaders(upReq.Header, r.Header)
	for key, value := range resolved.Headers {
		upReq.Header.Set(key, value)
	}
	upRes, err := p.cfg.HTTP.Do(upReq)
	if err != nil {
		p.writeJSON(w, http.StatusBadGateway, map[string]string{"error": "upstream_unreachable"})
		return
	}
	defer upRes.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(upRes.Body, maxBody))
	if err != nil {
		http.Error(w, "bad upstream body", http.StatusBadGateway)
		return
	}
	if host == logicalGitHub && r.Method == http.MethodPost && strings.HasSuffix(path, "/pulls") && upRes.StatusCode >= 200 && upRes.StatusCode < 300 {
		p.capturePR(sessionID, upRes.StatusCode, respBody)
	}
	_ = p.cfg.Audit.Write(r.Context(), audit.Event{
		SessionID: sessionID, PrincipalID: authz.PrincipalID,
		Action: "egress.forward", Decision: "allow",
		Detail: map[string]any{"host": host, "method": r.Method, "path": path, "status": upRes.StatusCode},
	})
	if ct := upRes.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.WriteHeader(upRes.StatusCode)
	_, _ = w.Write(respBody)
}

func (p *Proxy) capturePR(sessionID string, status int, body []byte) {
	var parsed struct {
		Number  int    `json:"number"`
		HTMLURL string `json:"html_url"`
		URL     string `json:"url"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return
	}
	prURL := parsed.HTMLURL
	if prURL == "" {
		prURL = parsed.URL
	}
	if prURL == "" {
		return
	}
	p.cfg.Artifacts.Put(Artifact{SessionID: sessionID, PRURL: prURL, Number: parsed.Number, UpstreamStatus: status})
}

func (p *Proxy) authorize(ctx context.Context, sessionID, host, method, path string, port int) (Authz, policy.Decision, bool) {
	if !sessionIDPattern.MatchString(sessionID) {
		return Authz{}, policy.Decision{}, false
	}
	decision := p.cfg.Policy.Decide("internal", host, method, path, port)
	if p.cfg.Control != nil && !p.cfg.Standalone {
		authz, err := p.cfg.Control.Authorize(ctx, sessionID, host, method, path, port)
		if err != nil {
			return Authz{Allow: false, Reason: "control_plane_error", Guidance: "Authorization could not be checked."}, decision, true
		}
		if !policy.Phase1Allows(authz.InfoClass) {
			authz.Allow = false
			authz.Reason = "class_unknown"
			authz.Guidance = policy.ClassGuidance(authz.InfoClass)
		}
		classDecision := p.cfg.Policy.Decide(authz.InfoClass, host, method, path, port)
		authz, classDecision = p.applyGrant(sessionID, host, method, path, port, authz, classDecision)
		return authz, classDecision, true
	}
	if !p.cfg.Standalone {
		return Authz{Allow: false, Reason: "no_control_plane", Guidance: "The proxy has no control plane."}, decision, true
	}
	authz := Authz{Allow: decision.Allow, InfoClass: "internal", PrincipalID: "standalone", Scheme: "", Reason: decision.Reason, Guidance: decision.Guidance}
	authz, decision = p.applyGrant(sessionID, host, method, path, port, authz, decision)
	return authz, decision, true
}

func (p *Proxy) applyGrant(sessionID, host, method, path string, port int, authz Authz, decision policy.Decision) (Authz, policy.Decision) {
	if (decision.Allow && authz.Allow) || p.cfg.Book == nil {
		return authz, decision
	}
	class := authz.InfoClass
	if class == "" {
		class = decision.InfoClass
	}
	if class == "confidential" && (strings.EqualFold(host, logicalAnthropic) || strings.EqualFold(host, "api.openai.com")) {
		return authz, decision
	}
	if p.cfg.Book.Allows(sessionID, host, method, path, port) {
		authz.Allow = true
		authz.Reason = "approval_grant"
		decision.Allow = true
		decision.Reason = "approval_grant"
		decision.Guidance = ""
	}
	return authz, decision
}

func (p *Proxy) openApproval(w http.ResponseWriter, r *http.Request) {
	if !p.internalOK(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var body struct {
		SessionID    string `json:"session_id"`
		Host         string `json:"host"`
		Port         int    `json:"port"`
		Method       string `json:"method"`
		PathPrefix   string `json:"path_prefix"`
		Kind         string `json:"kind"`
		CurrentClass string `json:"current_class"`
		TargetClass  string `json:"target_class"`
		AgentReason  string `json:"agent_reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if body.Kind == "" {
		body.Kind = "egress"
	}
	item, err := p.cfg.Book.Open(approval.Request{
		Kind: body.Kind, SessionID: body.SessionID, Host: body.Host, Port: body.Port,
		Method: body.Method, PathPrefix: body.PathPrefix, CurrentClass: body.CurrentClass,
		TargetClass: body.TargetClass, AgentReason: body.AgentReason,
	})
	if err != nil {
		p.writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	p.writeJSON(w, http.StatusCreated, item)
}

func (p *Proxy) decideApproval(w http.ResponseWriter, r *http.Request) {
	if !p.internalOK(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/internal/approvals/"), "/decision")
	var body struct {
		Status    string `json:"status"`
		DecidedBy string `json:"decided_by"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	item, err := p.cfg.Book.Decide(id, body.Status, body.DecidedBy)
	if err != nil {
		p.writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	if item.Kind == "class_raise" && item.Status == "approved" {
		_ = p.cfg.Conns.Close(item.SessionID)
	}
	w.Header().Set("X-Connection-Generation", strconvItoa(item.Generation))
	p.writeJSON(w, http.StatusOK, item)
}

func strconvItoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [16]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func (p *Proxy) askLLM(ctx context.Context, sessionID, class, model string) (bool, string, string, error) {
	if model == "" {
		model = "claude-sonnet"
	}
	payload, _ := json.Marshal(map[string]string{"session_id": sessionID, "info_class": class, "model": model})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(p.cfg.LLMGatewayURL, "/")+"/internal/llm/authorize", bytes.NewReader(payload))
	if err != nil {
		return false, "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.cfg.InternalToken != "" {
		req.Header.Set("Authorization", "Bearer "+p.cfg.InternalToken)
	}
	res, err := p.cfg.HTTP.Do(req)
	if err != nil {
		return false, "", "", err
	}
	defer res.Body.Close()
	var parsed struct {
		Allow    bool   `json:"allow"`
		Route    string `json:"route"`
		Guidance string `json:"guidance"`
	}
	if err := json.NewDecoder(res.Body).Decode(&parsed); err != nil {
		return false, "", "", err
	}
	return parsed.Allow, parsed.Route, parsed.Guidance, nil
}

func (p *Proxy) deny(w http.ResponseWriter, r *http.Request, sessionID string, decision policy.Decision) {
	_ = p.cfg.Audit.Write(r.Context(), audit.Event{
		SessionID: sessionID,
		Action:    "egress.deny",
		Decision:  "deny",
		Detail:    map[string]any{"path": r.URL.Path, "reason": decision.Reason, "info_class": decision.InfoClass},
	})
	p.writeJSON(w, http.StatusForbidden, map[string]string{
		"error":      "egress_denied",
		"reason":     decision.Reason,
		"guidance":   decision.Guidance,
		"info_class": decision.InfoClass,
	})
}

func (p *Proxy) internalOK(r *http.Request) bool {
	if p.cfg.InternalToken == "" {
		return false
	}
	return r.Header.Get("Authorization") == "Bearer "+p.cfg.InternalToken
}

func (p *Proxy) writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func copySafeHeaders(dst, src http.Header) {
	for _, key := range []string{"Content-Type", "Accept", "User-Agent", "X-Session-Id"} {
		if value := src.Get(key); value != "" && key != "X-Session-Id" {
			dst.Set(key, value)
		}
	}
}
