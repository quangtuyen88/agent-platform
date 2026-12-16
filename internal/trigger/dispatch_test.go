package trigger

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

type recordingOpener struct {
	calls []OpenRequest
}

func (r *recordingOpener) Open(_ context.Context, req OpenRequest) (string, error) {
	r.calls = append(r.calls, req)
	return "55555555-5555-4555-8555-555555555555", nil
}

func TestUseCasesOpenSessions(t *testing.T) {
	engine, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if err := LoadDir(engine, filepath.Join("..", "..", "usecases")); err != nil {
		t.Fatal(err)
	}
	opener := &recordingOpener{}
	flaky := map[string]any{
		"type":       "issues.labeled",
		"label":      map[string]any{"name": "flaky-test"},
		"sender":     map[string]any{"type": "User", "login": "ada"},
		"repository": map[string]any{"full_name": "org/service-a"},
	}
	_, sessionID, err := Dispatch(context.Background(), engine, opener, "fix-flaky-test", flaky, time.Now().UTC())
	if err != nil || sessionID == "" || len(opener.calls) != 1 || opener.calls[0].Repo != "org/service-a" || opener.calls[0].TriggerSource != "event" {
		t.Fatal(sessionID, opener.calls, err)
	}
	alert := map[string]any{
		"type":         "firing",
		"commonLabels": map[string]any{"severity": "critical"},
	}
	_, sessionID, err = Dispatch(context.Background(), engine, opener, "alert-patrol", alert, time.Now().UTC())
	if err != nil || opener.calls[1].InfoClass != "confidential" || opener.calls[1].PrincipalName != "sa:alert-patrol" || opener.calls[1].Repo != "acme/ops" {
		t.Fatal(sessionID, opener.calls, err)
	}
	monday := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	rows := Tick(context.Background(), engine, opener, monday)
	found := false
	for _, row := range rows {
		if row["id"] == "meeting-minutes" && row["sessionId"] == sessionID {
			found = true
		}
	}
	if !found || opener.calls[2].TriggerSource != "schedule" || opener.calls[2].Repo != "acme/docs" {
		t.Fatal(rows, opener.calls)
	}
	_, _, err = Dispatch(context.Background(), engine, nil, "fix-flaky-test", flaky, time.Now().UTC())
	if err == nil {
		t.Fatal("missing opener was accepted")
	}
}

func TestHTTPOpenerPostsTheControlPlane(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Path
		if r.Header.Get("Authorization") != "Bearer dev-only-not-a-secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"55555555-5555-4555-8555-555555555555"}`))
	}))
	defer server.Close()
	id, err := (HTTPControlPlane{Base: server.URL, Token: "dev-only-not-a-secret"}).Open(context.Background(), OpenRequest{Repo: "acme/docs"})
	if err != nil || id == "" || got != "/api/internal/sessions/open" {
		t.Fatal(id, got, err)
	}
}
