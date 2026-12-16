package policy

import (
	"strings"
	"testing"
)

const classesYAML = `
classes:
  - id: internal
    rank: 10
    description: internal
    enabled: true
    tools: [github]
    viewers: group:all-employees
    egress_policy: internal-default
    model_route: external-approved
    allowed_models: [claude-sonnet]
  - id: confidential
    rank: 20
    description: confidential
    enabled: false
    tools: [github]
    viewers: group:confidential-cleared
    egress_policy: confidential-minimal
    model_route: local
    allowed_models: []
`

const allowYAML = `
policies:
  internal-default:
    - host: api.github.com
      port: 443
      methods: [GET, POST]
      path_prefix: /repos/
    - host: api.anthropic.com
      port: 443
      methods: [POST]
      path_prefix: /v1/
  confidential-minimal: []
`

func testSet(t *testing.T) *Set {
	t.Helper()
	set, err := Parse([]byte(classesYAML), []byte(allowYAML))
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func TestDenyByDefault(t *testing.T) {
	set := testSet(t)
	d := set.Decide("internal", "evil.example.com", "GET", "/", 443)
	if d.Allow {
		t.Fatal("expected deny")
	}
	if d.Reason != "deny_by_default" {
		t.Fatalf("reason %s", d.Reason)
	}
	if d.Guidance == "" {
		t.Fatal("missing guidance")
	}
}

func TestAllowsGitHubAndAnthropic(t *testing.T) {
	set := testSet(t)
	gh := set.Decide("internal", "api.github.com", "POST", "/repos/acme/app/pulls", 443)
	if !gh.Allow {
		t.Fatal(gh)
	}
	llm := set.Decide("internal", "api.anthropic.com", "POST", "/v1/messages", 443)
	if !llm.Allow {
		t.Fatal(llm)
	}
	user := set.Decide("internal", "api.github.com", "GET", "/user", 443)
	if user.Allow {
		t.Fatal("path outside /repos/ must be denied")
	}
}

func TestSuffixHostDoesNotMatch(t *testing.T) {
	set := testSet(t)
	d := set.Decide("internal", "api.github.com.evil.example", "POST", "/repos/acme/app/pulls", 443)
	if d.Allow {
		t.Fatal("suffix host must not match")
	}
}

func TestConfidentialBlocksExternalModelsWhenEnabled(t *testing.T) {
	flipped := strings.Replace(classesYAML, "id: confidential\n    rank: 20\n    description: confidential\n    enabled: false", "id: confidential\n    rank: 20\n    description: confidential\n    enabled: true", 1)
	flipped = strings.Replace(flipped, "allowed_models: []", "allowed_models: [vllm, sglang]", 1)
	allow := strings.Replace(allowYAML, "confidential-minimal: []", `confidential-minimal:
    - host: api.github.com
      port: 443
      methods: [GET, POST]
      path_prefix: /repos/
    - host: api.anthropic.com
      port: 443
      methods: [POST]
      path_prefix: /v1/`, 1)
	set, err := Parse([]byte(flipped), []byte(allow))
	if err != nil {
		t.Fatal(err)
	}
	if !set.Enabled("confidential") {
		t.Fatal("enabled confidential must be accepted")
	}
	gh := set.Decide("confidential", "api.github.com", "POST", "/repos/acme/app/pulls", 443)
	if !gh.Allow {
		t.Fatal(gh)
	}
	llm := set.Decide("confidential", "api.anthropic.com", "POST", "/v1/messages", 443)
	if llm.Allow || llm.Reason != "external_model_blocked" {
		t.Fatal(llm)
	}
	if err := set.Raise("confidential", "internal"); err == nil {
		t.Fatal("downgrade must be refused")
	}
	if err := set.Raise("internal", "confidential"); err != nil {
		t.Fatal(err)
	}
	route := set.Route("confidential", "claude-sonnet")
	if route.Allow {
		t.Fatal(route)
	}
	local := set.Route("confidential", "vllm")
	if !local.Allow || local.Policy != "local" {
		t.Fatal(local)
	}
}

func TestDisabledConfidentialFailsClosed(t *testing.T) {
	set := testSet(t)
	if set.Enabled("confidential") {
		t.Fatal("disabled confidential must stay closed")
	}
	d := set.Decide("confidential", "api.github.com", "POST", "/repos/acme/app/pulls", 443)
	if d.Allow || !strings.Contains(d.Guidance, "fails closed") {
		t.Fatal(d)
	}
	if set.Decide("secret", "api.github.com", "GET", "/", 443).Allow {
		t.Fatal("unknown class must fail closed")
	}
}

func TestRepoPolicyFiles(t *testing.T) {
	set, err := Load("../../usecases/_policy/info-classes.yaml", "../../deploy/egress/allowlist.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !set.Enabled("internal") || !set.Enabled("confidential") {
		t.Fatal("repo policy must enable internal and confidential")
	}
	if !set.Decide("internal", "api.github.com", "POST", "/repos/acme/app/pulls", 443).Allow {
		t.Fatal("github pulls should be allowed")
	}
	if set.Decide("confidential", "api.anthropic.com", "POST", "/v1/messages", 443).Allow {
		t.Fatal("confidential must not reach anthropic")
	}
	if !set.Route("confidential", "vllm").Allow {
		t.Fatal("vllm is the confidential route")
	}
}

func TestUnknownClassDenied(t *testing.T) {
	set := testSet(t)
	if set.Enabled("secret") {
		t.Fatal()
	}
	d := set.Decide("secret", "api.github.com", "GET", "/repos/a/b", 443)
	if d.Allow {
		t.Fatal()
	}
}
