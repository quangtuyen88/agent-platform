package launcher

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeApply struct {
	objs []map[string]any
}

func (f *fakeApply) Apply(obj map[string]any) error {
	f.objs = append(f.objs, obj)
	return nil
}

func (f *fakeApply) Delete(namespace, name string) error { return nil }

func TestCreateDoesNotAcceptEnvAndHasPlaceholderOnly(t *testing.T) {
	fake := &fakeApply{}
	srv := &Server{Applier: fake, InternalToken: "dev-only-not-a-secret", Defaults: CreateRequest{
		Image: "workspace:dev", Runtime: "fake", Relay: "direct", Namespace: "sandboxes",
	}}
	envReq := httptest.NewRequest(http.MethodPost, "/v1/sandboxes", bytes.NewReader([]byte(`{"sessionId":"11111111-1111-4111-8111-111111111111","repo":"acme/app","task":"fix typo","infoClass":"internal","env":{"GITHUB_TOKEN":"ghu_nope"}}`)))
	envReq.Header.Set("Authorization", "Bearer dev-only-not-a-secret")
	envRes := httptest.NewRecorder()
	srv.ServeHTTP(envRes, envReq)
	if envRes.Code != http.StatusBadRequest {
		t.Fatal(envRes.Body.String())
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/sandboxes", bytes.NewReader([]byte(`{"sessionId":"11111111-1111-4111-8111-111111111111","repo":"acme/app","task":"fix typo","infoClass":"secret"}`)))
	req.Header.Set("Authorization", "Bearer dev-only-not-a-secret")
	res := httptest.NewRecorder()
	srv.ServeHTTP(res, req)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "fails closed") {
		t.Fatal(res.Code, res.Body.String())
	}
	ok := httptest.NewRequest(http.MethodPost, "/v1/sandboxes", bytes.NewReader([]byte(`{"sessionId":"11111111-1111-4111-8111-111111111111","repo":"acme/app","task":"fix typo","infoClass":"internal"}`)))
	ok.Header.Set("Authorization", "Bearer dev-only-not-a-secret")
	okRes := httptest.NewRecorder()
	srv.ServeHTTP(okRes, ok)
	if okRes.Code != http.StatusCreated {
		t.Fatal(okRes.Body.String())
	}
	raw, _ := json.Marshal(fake.objs[0])
	if bytes.Contains(raw, []byte("ghu_")) || bytes.Contains(raw, []byte("GITHUB_TOKEN")) {
		t.Fatal(string(raw))
	}
	if !bytes.Contains(raw, []byte("placeholder")) {
		t.Fatal("missing placeholder")
	}
}

func TestEnvProfileSelectsImageAndRuntimeClass(t *testing.T) {
	fake := &fakeApply{}
	srv := &Server{Applier: fake, InternalToken: "dev-only-not-a-secret"}
	req := httptest.NewRequest(http.MethodPost, "/v1/sandboxes", bytes.NewReader([]byte(`{"sessionId":"11111111-1111-4111-8111-111111111111","repo":"acme/app","task":"explore","infoClass":"internal","envProfile":"exploratory"}`)))
	req.Header.Set("Authorization", "Bearer dev-only-not-a-secret")
	res := httptest.NewRecorder()
	srv.ServeHTTP(res, req)
	if res.Code != http.StatusCreated {
		t.Fatal(res.Body.String())
	}
	raw, _ := json.Marshal(fake.objs[0])
	if !bytes.Contains(raw, []byte("workspace-playwright")) || !bytes.Contains(raw, []byte("gvisor")) {
		t.Fatal(string(raw))
	}
	if bytes.Contains(raw, []byte("docker.sock")) {
		t.Fatal("profile mounted a docker socket")
	}
	pentest := httptest.NewRequest(http.MethodPost, "/v1/sandboxes", bytes.NewReader([]byte(`{"sessionId":"22222222-2222-4222-8222-222222222222","repo":"acme/app","task":"review","infoClass":"confidential","envProfile":"pentest"}`)))
	pentest.Header.Set("Authorization", "Bearer dev-only-not-a-secret")
	pentestRes := httptest.NewRecorder()
	srv.ServeHTTP(pentestRes, pentest)
	if pentestRes.Code != http.StatusCreated {
		t.Fatal(pentestRes.Body.String())
	}
	raw, _ = json.Marshal(fake.objs[1])
	if !bytes.Contains(raw, []byte("workspace-dev")) || !bytes.Contains(raw, []byte("kata")) {
		t.Fatal(string(raw))
	}
}

func TestDeletePath(t *testing.T) {
	srv := &Server{Applier: &fakeApply{}, InternalToken: "dev-only-not-a-secret"}
	req := httptest.NewRequest(http.MethodDelete, "/v1/sandboxes/sandboxes/sb-11111111-1111-4111-8111-111111111111", nil)
	req.Header.Set("Authorization", "Bearer dev-only-not-a-secret")
	res := httptest.NewRecorder()
	srv.ServeHTTP(res, req)
	if res.Code != http.StatusNoContent {
		body, _ := io.ReadAll(res.Body)
		t.Fatal(res.Code, string(body))
	}
}
