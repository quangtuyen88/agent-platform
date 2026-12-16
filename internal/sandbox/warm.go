package sandbox

import (
	"fmt"
	"strings"

	"github.com/agent-platform/agent-platform/internal/audit"
)

// WarmPool is the extensions CR for pre-warmed sandboxes. Claims that inject
// per-session env cannot adopt a warm pod (the controller cold-starts them),
// so Phase 1 sessions use Build. The pool is still rendered so a cluster can
// pre-pull the workspace image.
func WarmPool(namespace, templateName string, replicas int) (map[string]any, error) {
	if templateName == "" {
		return nil, fmt.Errorf("template name is required")
	}
	if replicas < 0 {
		return nil, fmt.Errorf("replicas must be >= 0")
	}
	if namespace == "" {
		namespace = "sandboxes"
	}
	return map[string]any{
		"apiVersion": "extensions.agents.x-k8s.io/v1beta1",
		"kind":       "SandboxWarmPool",
		"metadata": map[string]any{
			"name":      "coding-agent",
			"namespace": namespace,
		},
		"spec": map[string]any{
			"replicas": replicas,
			"sandboxTemplateRef": map[string]any{
				"name": templateName,
			},
		},
	}, nil
}

// Template is the shared SandboxTemplate. networkPolicyManagement is Unmanaged
// because the controller's managed default allows public internet egress.
func Template(namespace, image, runtimeClassName string) map[string]any {
	podSpec := map[string]any{
		"restartPolicy":                "Never",
		"automountServiceAccountToken": false,
		"serviceAccountName":           "sandbox",
		"containers": []any{
			map[string]any{
				"name":  "agent",
				"image": image,
				"resources": map[string]any{
					"limits": map[string]any{"cpu": "2", "memory": "8Gi", "ephemeral-storage": "20Gi"},
				},
				"securityContext": map[string]any{
					"runAsNonRoot":             true,
					"allowPrivilegeEscalation": false,
					"capabilities":             map[string]any{"drop": []any{"ALL"}},
				},
			},
		},
	}
	if runtimeClassName != "" {
		podSpec["runtimeClassName"] = runtimeClassName
	}
	return map[string]any{
		"apiVersion": "extensions.agents.x-k8s.io/v1beta1",
		"kind":       "SandboxTemplate",
		"metadata": map[string]any{
			"name":      "coding-agent",
			"namespace": namespace,
		},
		"spec": map[string]any{
			"service":                 false,
			"networkPolicyManagement": "Unmanaged",
			"envVarsInjectionPolicy":  "Allowed",
			"podTemplate": map[string]any{
				"metadata": map[string]any{
					"labels": map[string]any{"agent-platform.io/sandbox": "true"},
				},
				"spec": podSpec,
			},
		},
	}
}

// Claim binds a warm-pool template to one session. Per-session env is only
// identity the agent needs (session, repo, class, task). Secret-looking values
// are rejected. The agent-sandbox controller cold-starts a claim that sets
// spec.env; the warm pool still pre-pulls the image so that start is local.
func Claim(namespace, template, sessionID, repo, task, infoClass string) (map[string]any, error) {
	if template == "" || sessionID == "" {
		return nil, fmt.Errorf("template and session are required")
	}
	env := map[string]string{
		"SESSION_ID": sessionID,
		"REPO":       repo,
		"INFO_CLASS": infoClass,
		"TASK":       task,
	}
	for key, value := range env {
		if audit.LooksLikeSecret(key) || audit.LooksLikeSecret(value) || strings.Contains(value, "ghu_") {
			return nil, fmt.Errorf("per-session env %s looks like a credential", key)
		}
	}
	if namespace == "" {
		namespace = "sandboxes"
	}
	vars := make([]any, 0, len(env))
	for key, value := range env {
		vars = append(vars, map[string]any{"name": key, "value": value})
	}
	return map[string]any{
		"apiVersion": "agents.x-k8s.io/v1beta1",
		"kind":       "SandboxClaim",
		"metadata": map[string]any{
			"name":      "claim-" + sessionID,
			"namespace": namespace,
		},
		"spec": map[string]any{
			"sandboxTemplateRef": map[string]any{"name": template},
			"env":                vars,
		},
	}, nil
}
