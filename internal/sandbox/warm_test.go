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
