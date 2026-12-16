package devcontainer

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Spec is the subset of devcontainer.json the workspace builder reads.
type Spec struct {
	Name         string            `json:"name"`
	Image        string            `json:"image"`
	PostCreate   string            `json:"postCreateCommand"`
	RemoteUser   string            `json:"remoteUser"`
	ContainerEnv map[string]string `json:"containerEnv"`
	Features     map[string]any    `json:"features"`
}

// Parse reads a devcontainer.json. Comments are not accepted; the file must be JSON.
// Values that look like credentials are rejected so a repo cannot smuggle a token
// into the sandbox env.
func Parse(raw []byte) (Spec, error) {
	var spec Spec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return Spec{}, fmt.Errorf("devcontainer: %w", err)
	}
	if strings.TrimSpace(spec.Image) == "" && len(spec.Features) == 0 {
		return Spec{}, fmt.Errorf("devcontainer needs an image or features")
	}
	for key, value := range spec.ContainerEnv {
		if looksSecret(key) || looksSecret(value) {
			return Spec{}, fmt.Errorf("devcontainer env %s looks like a credential", key)
		}
	}
	return spec, nil
}

func looksSecret(value string) bool {
	upper := strings.ToUpper(value)
	for _, needle := range []string{"GITHUB_TOKEN", "AKIA", "BEGIN ", "GHU_", "GHP_", "SK-ANT-"} {
		if strings.Contains(upper, needle) || strings.Contains(value, "ghu_") || strings.Contains(value, "sk-ant-") {
			return true
		}
	}
	return false
}
