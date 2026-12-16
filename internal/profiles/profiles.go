// Package profiles is the env-profile catalog the launcher applies per session.
package profiles

import "fmt"

// Profile is one sandbox shape: image, size, runtime class, and whether it needs dockerd.
type Profile struct {
	Name         string
	Image        string
	CPU          string
	Memory       string
	Ephemeral    string
	TTLSeconds   int
	RuntimeClass string
	Docker       bool
}

// Default is the catalog shipped with the platform. Names match env_profiles.name.
func Default() map[string]Profile {
	return map[string]Profile{
		"dev-default": {
			Name: "dev-default", Image: "agent-platform/workspace-base:dev",
			CPU: "2", Memory: "8Gi", Ephemeral: "20Gi", TTLSeconds: 14400, RuntimeClass: "gvisor",
		},
		"light": {
			Name: "light", Image: "agent-platform/workspace-light:dev",
			CPU: "500m", Memory: "1Gi", Ephemeral: "2Gi", TTLSeconds: 3600, RuntimeClass: "gvisor",
		},
		"pentest": {
			Name: "pentest", Image: "agent-platform/workspace-dev:dev",
			CPU: "2", Memory: "8Gi", Ephemeral: "20Gi", TTLSeconds: 7200, RuntimeClass: "kata", Docker: true,
		},
		"exploratory": {
			Name: "exploratory", Image: "agent-platform/workspace-playwright:dev",
			CPU: "2", Memory: "4Gi", Ephemeral: "8Gi", TTLSeconds: 7200, RuntimeClass: "gvisor",
		},
	}
}

// Select returns one profile. An unknown name fails closed.
func Select(name string) (Profile, error) {
	item, ok := Default()[name]
	if !ok || name == "" {
		return Profile{}, fmt.Errorf("unknown env profile %q", name)
	}
	return item, nil
}
