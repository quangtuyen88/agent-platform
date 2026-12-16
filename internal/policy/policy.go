// Package policy is the information-class catalog and the egress allowlist.
// Enforcement is fail-closed: unknown classes, disabled classes, and hosts
// that miss the allowlist are denied. Confidential sessions may run only when
// the catalog enables them, and they cannot reach an external model API.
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

// Class is one information class. Enabled is the catalog switch. Unknown ids
// are never enabled, even if a caller asks for them.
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

// Phase1Allows reports whether the id is one of the two platform classes.
// A true result is not permission to run: Enabled still has to be true, and
// confidential calls still cannot leave the VPC for a model API.
func Phase1Allows(class string) bool {
	switch strings.ToLower(strings.TrimSpace(class)) {
	case "internal", "confidential":
		return true
	default:
		return false
	}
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
			Reason:    "class_unknown",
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
	host = strings.ToLower(strings.TrimSpace(host))
	method = strings.ToUpper(strings.TrimSpace(method))
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if c.ModelRoute == "local" && externalModelHost(host) {
		return Decision{
			Allow:     false,
			InfoClass: class,
			Policy:    c.EgressPolicy,
			Reason:    "external_model_blocked",
			Guidance:  "Confidential sessions cannot call an external model API. The gateway routes them to vLLM or SGLang inside the VPC.",
		}
	}
	for _, rule := range s.Policies[c.EgressPolicy] {
		if !ruleMatches(rule, host, method, path, port) {
			continue
		}
		return Decision{Allow: true, InfoClass: class, Policy: c.EgressPolicy, Reason: "allowlist_match"}
	}
	return Decision{
		Allow:     false,
		InfoClass: class,
		Policy:    c.EgressPolicy,
		Reason:    "deny_by_default",
		Guidance:  "Destination is not allowlisted. Call request_egress with host, port, method, and path. The reason you write is shown to the reviewer and is not used to score risk.",
	}
}

// Route selects the model upstream for a class. The agent does not choose the route.
func (s *Set) Route(class, model string) Decision {
	class = strings.ToLower(strings.TrimSpace(class))
	if !s.Enabled(class) {
		return Decision{Allow: false, InfoClass: class, Reason: "class_disabled", Guidance: ClassGuidance(class)}
	}
	c := s.Classes[class]
	model = strings.TrimSpace(model)
	if model == "" && len(c.AllowedModels) > 0 {
		model = c.AllowedModels[0]
	}
	if c.ModelRoute == "local" {
		if externalModelName(model) || !containsFold(c.AllowedModels, model) {
			return Decision{
				Allow: false, InfoClass: class, Reason: "external_model_blocked",
				Guidance: "This class only accepts an in-VPC model (vLLM or SGLang).",
			}
		}
		return Decision{Allow: true, InfoClass: class, Policy: "local", Reason: "local_route"}
	}
	if c.ModelRoute != "external-approved" || !containsFold(c.AllowedModels, model) || localModelName(model) {
		return Decision{Allow: false, InfoClass: class, Reason: "model_not_allowed", Guidance: "That model is not on the approved route for this class."}
	}
	return Decision{Allow: true, InfoClass: class, Policy: "external-approved", Reason: "external_approved"}
}

// Raise refuses a same-class or lower-class change. There is no downgrade path.
func (s *Set) Raise(from, to string) error {
	from = strings.ToLower(strings.TrimSpace(from))
	to = strings.ToLower(strings.TrimSpace(to))
	current, ok := s.Classes[from]
	if !ok {
		return fmt.Errorf("current class %s is unknown", from)
	}
	next, ok := s.Classes[to]
	if !ok || !next.Enabled {
		return fmt.Errorf("target class %s is not enabled", to)
	}
	if next.Rank <= current.Rank {
		return fmt.Errorf("refusing downgrade from %s (rank %d) to %s (rank %d)", from, current.Rank, to, next.Rank)
	}
	return nil
}

// AllowsTool reports whether a class may call an MCP tool.
func (s *Set) AllowsTool(class, tool string) bool {
	c, ok := s.Classes[strings.ToLower(strings.TrimSpace(class))]
	if !ok || !c.Enabled {
		return false
	}
	return containsFold(c.Tools, tool)
}

// ViewerGroup is the SSO group allowed to read sessions of this class.
func (s *Set) ViewerGroup(class string) string {
	c, ok := s.Classes[strings.ToLower(strings.TrimSpace(class))]
	if !ok {
		return ""
	}
	return c.Viewers
}

// ClassGuidance is the fail-closed message for a class the platform will not run.
func ClassGuidance(class string) string {
	switch strings.ToLower(strings.TrimSpace(class)) {
	case "confidential":
		return "Class confidential fails closed until it is enabled, and even then it cannot call an external model API."
	case "internal":
		return "Class internal uses the approved external model route."
	default:
		return "Unknown information class. The platform fails closed."
	}
}

func ruleMatches(rule Rule, host, method, path string, port int) bool {
	if !strings.EqualFold(rule.Host, host) {
		return false
	}
	if rule.Port != 0 && rule.Port != port {
		return false
	}
	if len(rule.Methods) > 0 && !containsFold(rule.Methods, method) {
		return false
	}
	prefix := rule.PathPrefix
	if prefix == "" {
		prefix = "/"
	}
	return strings.HasPrefix(path, prefix)
}

func externalModelHost(host string) bool {
	switch strings.ToLower(host) {
	case "api.anthropic.com", "api.openai.com":
		return true
	default:
		return false
	}
}

func externalModelName(model string) bool {
	model = strings.ToLower(model)
	return strings.HasPrefix(model, "claude") || strings.HasPrefix(model, "gpt") || strings.Contains(model, "openai")
}

func localModelName(model string) bool {
	switch strings.ToLower(model) {
	case "vllm", "sglang", "local-model":
		return true
	default:
		return false
	}
}

func containsFold(list []string, want string) bool {
	for _, item := range list {
		if strings.EqualFold(item, want) {
			return true
		}
	}
	return false
}
