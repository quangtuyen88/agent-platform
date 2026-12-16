package usecase

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestUseCaseTemplatesHaveAgentPrincipalAndProfile(t *testing.T) {
	root := filepath.Join("..", "..", "usecases")
	required := []string{
		"pr-from-request.yaml",
		"flaky-test-fix.yaml",
		"alert-patrol.yaml",
		"pentest.yaml",
		"exploratory-testing.yaml",
		"meeting-minutes.yaml",
	}
	for _, name := range required {
		raw, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			t.Fatal(name, err)
		}
		for _, key := range []string{"name", "agent", "principal", "env_profile", "info_class"} {
			if doc[key] == nil || doc[key] == "" {
				t.Fatalf("%s missing %s", name, key)
			}
		}
	}
}
