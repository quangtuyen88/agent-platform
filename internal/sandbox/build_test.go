package sandbox

import (
	"strings"
	"testing"
	"time"
)

func sample() Request {
	return Request{
		SessionID:        "11111111-1111-4111-8111-111111111111",
		Repo:             "acme/app",
		Task:             "fix the typo in the readme",
		InfoClass:        "internal",
		Image:            "agent-platform/workspace-base:dev",
		Runtime:          "fake",
		RuntimeClassName: "gvisor",
		TTL:              4 * time.Hour,
		Now:              time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC),
	}
}

func TestBuildUsesDeckLimitsAndNeverRestarts(t *testing.T) {
	obj, raw, err := Build(sample())
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{
		"apiVersion: agents.x-k8s.io/v1beta1",
		"kind: Sandbox",
		"restartPolicy: Never",
		"runtimeClassName: gvisor",
		"cpu: \"2\"",
		"memory: 8Gi",
		"ephemeral-storage: 20Gi",
		"automountServiceAccountToken: false",
		"shutdownPolicy: Delete",
		"command:",
		"- claude",
		"- -p",
		"value: placeholder",
		"envoy-relay",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q\n%s", want, text)
		}
	}
	for _, banned := range []string{"ghu_", "ghp_", "sk-ant-", "AKIA", "BEGIN RSA", "BEGIN PRIVATE", "Bearer "} {
		if strings.Contains(text, banned) {
			t.Fatalf("banned %s in manifest", banned)
		}
	}
	spec := obj["spec"].(map[string]any)
	if spec["shutdownTime"] != "2026-12-16T04:00:00Z" {
		t.Fatalf("shutdown %v", spec["shutdownTime"])
	}
}

func TestUnknownClassFailsClosed(t *testing.T) {
	req := sample()
	req.InfoClass = "secret"
	_, _, err := Build(req)
	if err == nil || !strings.Contains(err.Error(), "fails closed") {
		t.Fatal(err)
	}
}

func TestConfidentialSandboxAndCodexCommand(t *testing.T) {
	req := sample()
	req.InfoClass = "confidential"
	req.Runtime = "codex"
	req.Skills = []string{"review"}
	_, raw, err := Build(req)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{"value: confidential", "- codex", "- exec", "value: review"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %s\n%s", want, text)
		}
	}
}

func TestTaskThatLooksLikeATokenIsRejected(t *testing.T) {
	req := sample()
	req.Task = "please use ghu_thisisnotreal"
	if _, _, err := Build(req); err == nil {
		t.Fatal("expected rejection")
	}
}

func TestDirectRelayOmitsEnvoyAndStillHasNoToken(t *testing.T) {
	req := sample()
	req.Relay = "direct"
	req.RuntimeClassName = ""
	_, raw, err := Build(req)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, "envoy-relay") || strings.Contains(text, "runtimeClassName") {
		t.Fatal(text)
	}
	if !strings.Contains(text, "http://egress-proxy.agent-platform.svc.cluster.local:8080") {
		t.Fatal("direct proxy url missing")
	}
}

func TestKindSizedResourcesOverride(t *testing.T) {
	req := sample()
	req.Resources = Resources{CPU: "200m", Memory: "256Mi", EphemeralStorage: "1Gi"}
	_, raw, err := Build(req)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, "memory: 8Gi") {
		t.Fatal("default memory leaked into override")
	}
	if !strings.Contains(text, "memory: 256Mi") {
		t.Fatal(text)
	}
}
