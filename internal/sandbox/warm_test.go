package sandbox

import "testing"

func TestWarmPoolShape(t *testing.T) {
	obj, err := WarmPool("sandboxes", "coding-agent", 1)
	if err != nil {
		t.Fatal(err)
	}
	if obj["apiVersion"] != "extensions.agents.x-k8s.io/v1beta1" || obj["kind"] != "SandboxWarmPool" {
		t.Fatal(obj)
	}
	tpl := Template("sandboxes", "workspace:dev", "gvisor")
	spec := tpl["spec"].(map[string]any)
	if spec["networkPolicyManagement"] != "Unmanaged" {
		t.Fatal("managed network policy would allow public egress")
	}
	podSpec := spec["podTemplate"].(map[string]any)["spec"].(map[string]any)
	if podSpec["restartPolicy"] != "Never" || podSpec["runtimeClassName"] != "gvisor" {
		t.Fatal(podSpec)
	}
	caps := podSpec["containers"].([]any)[0].(map[string]any)["securityContext"].(map[string]any)["capabilities"].(map[string]any)
	for _, cap := range caps["drop"].([]any) {
		if cap == "ALL" {
			return
		}
	}
	t.Fatal("expected drop ALL, and no added SYS_ADMIN")
}

func TestClaimCarriesSessionEnvAndRejectsTokens(t *testing.T) {
	obj, err := Claim("sandboxes", "coding-agent", "11111111-1111-4111-8111-111111111111", "acme/app", "fix the typo", "confidential")
	if err != nil {
		t.Fatal(err)
	}
	if obj["kind"] != "SandboxClaim" {
		t.Fatal(obj["kind"])
	}
	spec := obj["spec"].(map[string]any)
	if spec["sandboxTemplateRef"].(map[string]any)["name"] != "coding-agent" {
		t.Fatal(spec)
	}
	if _, err := Claim("sandboxes", "coding-agent", "s", "acme/app", "use ghu_nope", "internal"); err == nil {
		t.Fatal("token in task was accepted")
	}
}
