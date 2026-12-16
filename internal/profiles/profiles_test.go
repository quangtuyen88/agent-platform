package profiles

import (
	"os"
	"strings"
	"testing"
)

func TestSelectsKnownProfiles(t *testing.T) {
	light, err := Select("light")
	if err != nil || !strings.Contains(light.Image, "workspace-light") || light.Docker {
		t.Fatal(light, err)
	}
	exploratory, err := Select("exploratory")
	if err != nil || !strings.Contains(exploratory.Image, "playwright") {
		t.Fatal(exploratory, err)
	}
	pentest, err := Select("pentest")
	if err != nil || pentest.RuntimeClass != "kata" || !pentest.Docker {
		t.Fatal(pentest, err)
	}
	if _, err := Select("missing"); err == nil {
		t.Fatal("unknown profile was accepted")
	}
}

func TestDevImageInstallsRootlessDockerdAndNotTheHostSocket(t *testing.T) {
	docker, err := os.ReadFile("../../images/workspace-dev/Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile("../../images/workspace-dev/rootless-dockerd.sh")
	if err != nil {
		t.Fatal(err)
	}
	text := string(docker) + "\n" + string(script)
	for _, needle := range []string{"docker.io", "rootless-dockerd", "dockerd", "pentest-check", "uidmap", "/etc/subuid"} {
		if !strings.Contains(text, needle) {
			t.Fatalf("missing %s", needle)
		}
	}
	if strings.Contains(text, "/var/run/docker.sock:/var/run/docker.sock") {
		t.Fatal("image mounts the host docker socket")
	}
	play, err := os.ReadFile("../../images/workspace-playwright/Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(play), "mcr.microsoft.com/playwright:") {
		t.Fatal(string(play))
	}
}
