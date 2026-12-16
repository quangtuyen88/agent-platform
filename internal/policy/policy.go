// Package policy is the Phase 1 information-class and egress allowlist.
// Enforcement is fail-closed: unknown classes, disabled classes, and hosts
// that miss the allowlist are denied.
package policy

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Rule is one static allowlist entry. Host match is exact.
type Rule struct {
	Host       string   `yaml:"host"`
	Port       int      `yaml:"port"`
	Methods    []string `yaml:"methods"`
	PathPrefix string   `yaml:"path_prefix"`
}

// Class is one information class. Enabled is necessary but not sufficient in
// Phase 1: Phase1Allows also has to accept the id.
type Class struct {
	ID            string   `yaml:"id"`
	Rank          int      `yaml:"rank"`
	Description   string   `yaml:"description"`
	Enabled       bool     `yaml:"enabled"`
	Tools         []string `yaml:"tools"`
	Viewers       string   `yaml:"viewers"`
	EgressPolicy  string   `yaml:"egress_policy"`
	ModelRoute    string   `yaml:"model_route"`
	AllowedModels []string `yaml:"allowed_models"`
}

// Set is the loaded policy bundle.
type Set struct {
	Classes  map[string]Class
	Policies map[string][]Rule
}

// Decision is the result of an authorization check. Guidance is safe to show
// to an agent; it never includes credentials.
type Decision struct {
	Allow     bool
	InfoClass string
	Policy    string
	Reason    string
	Guidance  string
}

type classesFile struct {
	Classes []Class `yaml:"classes"`
}

type allowFile struct {
	Policies map[string][]Rule `yaml:"policies"`
}

// Load reads the class catalog and the allowlist.
func Load(classesPath, allowPath string) (*Set, error) {
	cb, err := os.ReadFile(classesPath)
	if err != nil {
		return nil, fmt.Errorf("read classes: %w", err)
	}
	ab, err := os.ReadFile(allowPath)
	if err != nil {
		return nil, fmt.Errorf("read allowlist: %w", err)
	}
	return Parse(cb, ab)
}

// Parse builds a Set from YAML bytes.
func Parse(classesYAML, allowYAML []byte) (*Set, error) {
	var cf classesFile
	if err := yaml.Unmarshal(classesYAML, &cf); err != nil {
		return nil, fmt.Errorf("parse classes: %w", err)
	}
	var af allowFile
	if err := yaml.Unmarshal(allowYAML, &af); err != nil {
		return nil, fmt.Errorf("parse allowlist: %w", err)
	}
	set := &Set{Classes: map[string]Class{}, Policies: map[string][]Rule{}}
	for _, class := range cf.Classes {
		id := strings.ToLower(strings.TrimSpace(class.ID))
		if id == "" {
			return nil, fmt.Errorf("class id is empty")
		}
		class.ID = id
		if _, exists := set.Classes[id]; exists {
			return nil, fmt.Errorf("duplicate class %s", id)
		}
		set.Classes[id] = class
	}
	for name, rules := range af.Policies {
		set.Policies[name] = rules
	}
	if _, ok := set.Classes["internal"]; !ok {
		return nil, fmt.Errorf("class catalog is missing internal")
	}
	return set, nil
}

// Phase1Allows is the code lock for this release. Confidential stays denied
// even if a config file flips enabled to true.
func Phase1Allows(class string) bool {
	return strings.EqualFold(strings.TrimSpace(class), "internal")
}

// Enabled reports whether a class may be used for a new session.
func (s *Set) Enabled(class string) bool {
	if !Phase1Allows(class) {
		return false
	}
	c, ok := s.Classes[strings.ToLower(strings.TrimSpace(class))]
	return ok && c.Enabled
}

// Decide authorizes one logical upstream call.
func (s *Set) Decide(class, host, method, path string, port int) Decision {
	class = strings.ToLower(strings.TrimSpace(class))
	if !Phase1Allows(class) {
		return Decision{
			Allow:     false,
			InfoClass: class,
			Reason:    "class_not_enabled_in_phase1",
			Guidance:  ClassGuidance(class),
		}
	}
	c, ok := s.Classes[class]
	if !ok || !c.Enabled {
		return Decision{
			Allow:     false,
			InfoClass: class,
			Reason:    "class_disabled",
			Guidance:  ClassGuidance(class),
		}
	}
	rules := s.Policies[c.EgressPolicy]
	host = strings.ToLower(strings.TrimSpace(host))
	method = strings.ToUpper(strings.TrimSpace(method))
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	for _, rule := range rules {
		if !strings.EqualFold(rule.Host, host) {
			continue
		}
		if rule.Port != 0 && rule.Port != port {
			continue
		}
		if len(rule.Methods) > 0 && !containsFold(rule.Methods, method) {
			continue
		}
		prefix := rule.PathPrefix
		if prefix == "" {
			prefix = "/"
		}
		if !strings.HasPrefix(path, prefix) {
			continue
		}
		return Decision{Allow: true, InfoClass: class, Policy: c.EgressPolicy, Reason: "allowlist_match"}
	}
	return Decision{
		Allow:     false,
		InfoClass: class,
		Policy:    c.EgressPolicy,
		Reason:    "deny_by_default",
		Guidance:  "Destination is not on the static allowlist for class internal. Phase 2 adds request_egress; Phase 1 cannot open new destinations.",
	}
}

// ClassGuidance is the fail-closed message for a class the platform will not run.
func ClassGuidance(class string) string {
	if strings.EqualFold(class, "confidential") {
		return "Class confidential is defined and disabled. Phase 1 fails closed and will not start a session."
	}
	return "Only the internal information class is enabled."
}

func containsFold(list []string, want string) bool {
	for _, item := range list {
		if strings.EqualFold(item, want) {
			return true
		}
	}
	return false
}
