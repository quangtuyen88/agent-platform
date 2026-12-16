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

func TestConfidentialFailsClosedEvenIfEnabled(t *testing.T) {
	flipped := strings.Replace(classesYAML, "id: confidential\n    rank: 20\n    description: confidential\n    enabled: false", "id: confidential\n    rank: 20\n    description: confidential\n    enabled: true", 1)
	set, err := Parse([]byte(flipped), []byte(allowYAML))
	if err != nil {
		t.Fatal(err)
	}
	if set.Enabled("confidential") {
		t.Fatal("phase 1 lock must ignore enabled: true on confidential")
	}
	d := set.Decide("confidential", "api.github.com", "POST", "/repos/acme/app/pulls", 443)
	if d.Allow {
		t.Fatal("confidential call must be denied")
	}
	if !strings.Contains(d.Guidance, "fails closed") {
		t.Fatalf("guidance %q", d.Guidance)
	}
}

func TestRepoPolicyFiles(t *testing.T) {
	set, err := Load("../../usecases/_policy/info-classes.yaml", "../../deploy/egress/allowlist.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !set.Enabled("internal") || set.Enabled("confidential") {
		t.Fatal("repo policy must enable only internal")
	}
	if !set.Decide("internal", "api.github.com", "POST", "/repos/acme/app/pulls", 443).Allow {
		t.Fatal("github pulls should be allowed")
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
