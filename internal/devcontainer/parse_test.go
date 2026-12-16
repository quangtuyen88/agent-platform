package devcontainer

import "testing"

func TestParseImageAndRejectsToken(t *testing.T) {
	spec, err := Parse([]byte(`{"name":"app","image":"mcr.microsoft.com/devcontainers/go:1","postCreateCommand":"go test ./...","containerEnv":{"REPO":"acme/app"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if spec.Image == "" || spec.PostCreate == "" {
		t.Fatal(spec)
	}
	if _, err := Parse([]byte(`{"image":"app","containerEnv":{"GITHUB_TOKEN":"ghu_nope"}}`)); err == nil {
		t.Fatal("token in devcontainer was accepted")
	}
	if _, err := Parse([]byte(`{}`)); err == nil {
		t.Fatal("empty devcontainer accepted")
	}
}
