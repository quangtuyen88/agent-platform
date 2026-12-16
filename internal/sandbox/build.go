// Package sandbox builds kubernetes-sigs/agent-sandbox Sandbox manifests.
// The manifest carries the task and a placeholder model key. It never carries
// a GitHub token, an Anthropic key, or a cloud credential.
package sandbox

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/agent-platform/agent-platform/internal/audit"
	"github.com/agent-platform/agent-platform/internal/policy"
	"sigs.k8s.io/yaml"
)

const (
	apiVersion = "agents.x-k8s.io/v1beta1"
	kind       = "Sandbox"
	// Placeholder is the only Anthropic key value allowed inside a sandbox.
	Placeholder = "placeholder"
)

// Resources is the container limit set. Zero values pick the deck defaults.
type Resources struct {
	CPU              string
	Memory           string
	EphemeralStorage string
}

// DeckResources is the example from the sandboxing deck: 2 CPU, 8Gi memory, 20Gi ephemeral storage.
func previewPort(req Request) int {
	if req.PreviewPort > 0 {
		return req.PreviewPort
	}
	return 3000
}

func DeckResources() Resources {
	return Resources{CPU: "2", Memory: "8Gi", EphemeralStorage: "20Gi"}
}

// Request describes one session sandbox.
type Request struct {
	SessionID        string
	Namespace        string
	Repo             string
	Task             string
	InfoClass        string
	Image            string
	Runtime          string
	Skills           []string
	RuntimeClassName string
	PreviewPort      int
	TTL              time.Duration
	ProxyServiceDNS  string
	Relay            string
	Resources        Resources
	ServiceAccount   string
	Now              time.Time
}

// Limits applied when the caller does not override them.
func (r Resources) orDefault() Resources {
	def := DeckResources()
	if r.CPU == "" {
		r.CPU = def.CPU
	}
	if r.Memory == "" {
		r.Memory = def.Memory
	}
	if r.EphemeralStorage == "" {
		r.EphemeralStorage = def.EphemeralStorage
	}
	return r
}

var (
	repoPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	uuidPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// Name returns the Sandbox object name for a session.
func Name(sessionID string) string {
	return "sb-" + sessionID
}

// Build returns the Sandbox object as a JSON-compatible map and as YAML.
func Build(req Request) (map[string]any, []byte, error) {
	if err := validate(req); err != nil {
		return nil, nil, err
	}
	if req.Namespace == "" {
		req.Namespace = "sandboxes"
	}
	if req.Runtime == "" {
		req.Runtime = "fake"
	}
	if req.TTL <= 0 {
		req.TTL = 4 * time.Hour
	}
	if req.Now.IsZero() {
		req.Now = time.Now().UTC()
	}
	if req.Relay == "" {
		req.Relay = "sidecar"
	}
	if req.ServiceAccount == "" {
		req.ServiceAccount = "sandbox"
	}
	if req.ProxyServiceDNS == "" {
		req.ProxyServiceDNS = "egress-proxy.agent-platform.svc.cluster.local"
	}
	resources := req.Resources.orDefault()
	egressURL := "http://" + req.ProxyServiceDNS + ":8080"
	if req.Relay == "sidecar" {
		egressURL = "http://127.0.0.1:15001"
	}
	command, args := agentCommand(req.Runtime, req.Task)
	falseVal := false
	agent := map[string]any{
		"name":            "agent",
		"image":           req.Image,
		"imagePullPolicy": "IfNotPresent",
		"command":         command,
		"args":            args,
		"ports":           []any{map[string]any{"name": "preview", "containerPort": int64(previewPort(req))}},
		"env": []any{
			map[string]any{"name": "SESSION_ID", "value": req.SessionID},
			map[string]any{"name": "REPO", "value": req.Repo},
			map[string]any{"name": "EGRESS_PROXY_URL", "value": egressURL},
			map[string]any{"name": "ANTHROPIC_BASE_URL", "value": egressURL + "/llm/anthropic"},
			map[string]any{"name": "ANTHROPIC_API_KEY", "value": Placeholder},
			map[string]any{"name": "AGENT_RUNTIME", "value": req.Runtime},
			map[string]any{"name": "INFO_CLASS", "value": req.InfoClass},
			map[string]any{"name": "SKILLS", "value": strings.Join(req.Skills, ",")},
		},
		"resources": map[string]any{
			"limits": map[string]any{
				"cpu":               resources.CPU,
				"memory":            resources.Memory,
				"ephemeral-storage": resources.EphemeralStorage,
			},
			"requests": map[string]any{
				"cpu":    "100m",
				"memory": "256Mi",
			},
		},
		"securityContext": map[string]any{
			"runAsNonRoot":             true,
			"runAsUser":                int64(65532),
			"allowPrivilegeEscalation": false,
			"capabilities":             map[string]any{"drop": []any{"ALL"}},
			"seccompProfile":           map[string]any{"type": "RuntimeDefault"},
		},
	}
	containers := []any{agent}
	volumes := []any{}
	if req.Relay == "sidecar" {
		// --concurrency 1: Envoy derives worker count from the CFS CPU quota.
		// A 200m limit rounds down to zero workers, and then the listener never binds.
		containers = append(containers, map[string]any{
			"name":  "envoy-relay",
			"image": "envoyproxy/envoy:v1.32.3",
			"args":  []any{"-c", "/etc/envoy/envoy.yaml", "--concurrency", "1", "--log-level", "warning"},
			"volumeMounts": []any{
				map[string]any{"name": "envoy", "mountPath": "/etc/envoy", "readOnly": true},
				map[string]any{"name": "envoy-tmp", "mountPath": "/tmp"},
			},
			"resources": map[string]any{
				"limits":   map[string]any{"cpu": "200m", "memory": "256Mi"},
				"requests": map[string]any{"cpu": "20m", "memory": "64Mi"},
			},
			"securityContext": map[string]any{
				"runAsNonRoot":             true,
				"runAsUser":                int64(65532),
				"allowPrivilegeEscalation": false,
				"capabilities":             map[string]any{"drop": []any{"ALL"}},
			},
		})
		volumes = append(volumes, map[string]any{
			"name": "envoy",
			"configMap": map[string]any{
				"name": "envoy-relay",
			},
		}, map[string]any{
			"name":     "envoy-tmp",
			"emptyDir": map[string]any{},
		})
	}
	podSpec := map[string]any{
		"restartPolicy":                 "Never",
		"automountServiceAccountToken":  falseVal,
		"enableServiceLinks":            falseVal,
		"serviceAccountName":            req.ServiceAccount,
		"terminationGracePeriodSeconds": int64(30),
		"containers":                    containers,
	}
	if req.RuntimeClassName != "" {
		podSpec["runtimeClassName"] = req.RuntimeClassName
	}
	if len(volumes) > 0 {
		podSpec["volumes"] = volumes
	}
	shutdown := req.Now.Add(req.TTL).UTC().Format(time.RFC3339)
	obj := map[string]any{
		"apiVersion": apiVersion,
		"kind":       kind,
		"metadata": map[string]any{
			"name":      Name(req.SessionID),
			"namespace": req.Namespace,
			"labels": map[string]any{
				"app.kubernetes.io/name":       "sandbox",
				"app.kubernetes.io/part-of":    "agent-platform",
				"agent-platform.io/session-id": req.SessionID,
				"agent-platform.io/info-class": "internal",
				"agent-platform.io/sandbox":    "true",
			},
		},
		"spec": map[string]any{
			"service":         true,
			"operatingMode":   "Running",
			"failedPodPolicy": "Retain",
			"shutdownTime":    shutdown,
			"shutdownPolicy":  "Delete",
			"podTemplate": map[string]any{
				"metadata": map[string]any{
					"labels": map[string]any{
						"app.kubernetes.io/name":       "sandbox",
						"agent-platform.io/session-id": req.SessionID,
						"agent-platform.io/info-class": req.InfoClass,
						"agent-platform.io/sandbox":    "true",
					},
				},
				"spec": podSpec,
			},
		},
	}
	raw, err := yaml.Marshal(obj)
	if err != nil {
		return nil, nil, err
	}
	if err := rejectSecrets(raw); err != nil {
		return nil, nil, err
	}
	return obj, raw, nil
}

func validate(req Request) error {
	if !uuidPattern.MatchString(req.SessionID) {
		return fmt.Errorf("session id must be a uuid")
	}
	if !repoPattern.MatchString(req.Repo) {
		return fmt.Errorf("repo must be owner/name")
	}
	if strings.TrimSpace(req.Task) == "" || len(req.Task) > 8000 {
		return fmt.Errorf("task length must be 1..8000")
	}
	if audit.LooksLikeSecret(req.Task) || audit.LooksLikeSecret(req.Repo) {
		return fmt.Errorf("task or repo looks like a credential")
	}
	if !policy.Phase1Allows(req.InfoClass) {
		return fmt.Errorf("%s", policy.ClassGuidance(req.InfoClass))
	}
	switch req.Runtime {
	case "", "fake", "claude", "claude-code", "codex", "openhands":
	default:
		return fmt.Errorf("runtime %q is not available", req.Runtime)
	}
	if req.Image == "" {
		return fmt.Errorf("image is required")
	}
	if req.Relay != "" && req.Relay != "sidecar" && req.Relay != "direct" {
		return fmt.Errorf("relay must be sidecar or direct")
	}
	return nil
}

func agentCommand(runtime, task string) ([]any, []any) {
	switch runtime {
	case "codex":
		return []any{"codex"}, []any{"exec", "--skip-git-repo-check", task}
	case "openhands":
		return []any{"openhands"}, []any{"--headless", "--task", task}
	default:
		return []any{"claude"}, []any{"-p", task, "--output-format", "json"}
	}
}

func rejectSecrets(raw []byte) error {
	text := string(raw)
	if strings.Contains(text, "BEGIN ") || strings.Contains(text, "AKIA") || strings.Contains(text, "ghu_") || strings.Contains(text, "ghp_") || strings.Contains(text, "github_pat_") || strings.Contains(text, "sk-ant-") {
		return fmt.Errorf("sandbox manifest contains credential material")
	}
	if !strings.Contains(text, "value: "+Placeholder) && !strings.Contains(text, "value: \""+Placeholder+"\"") {
		return fmt.Errorf("sandbox manifest is missing the placeholder model key")
	}
	return nil
}
