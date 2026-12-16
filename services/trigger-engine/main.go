package main

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/agent-platform/agent-platform/internal/trigger"
	"github.com/agent-platform/agent-platform/internal/webhooks"
)

func main() {
	engine, err := trigger.New()
	if err != nil {
		log.Fatal(err)
	}
	dir := os.Getenv("USECASES_DIR")
	if dir == "" {
		dir = "usecases"
	}
	if _, err := os.Stat(dir); err == nil {
		if err := trigger.LoadDir(engine, dir); err != nil {
			log.Fatal(err)
		}
	}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for now := range ticker.C {
			for _, row := range trigger.Tick(context.Background(), engine, opener(), now.UTC()) {
				if row["error"] != nil {
					log.Printf("schedule %v: %v", row["id"], row["error"])
				}
			}
		}
	}()
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/v1/triggers", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		var item trigger.Trigger
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&item); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := engine.Save(item); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{"id": item.ID})
	})
	mux.HandleFunc("/v1/triggers/test", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			CEL   string         `json:"cel"`
			Event map[string]any `json:"event"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		matched, err := engine.Test(body.CEL, body.Event)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"matched": matched})
	})
	mux.HandleFunc("/v1/schedules/tick", func(w http.ResponseWriter, r *http.Request) {
		now := time.Now().UTC()
		if raw := r.URL.Query().Get("at"); raw != "" {
			parsed, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				http.Error(w, "bad time", http.StatusBadRequest)
				return
			}
			now = parsed.UTC()
		}
		_ = json.NewEncoder(w).Encode(trigger.Tick(r.Context(), engine, opener(), now))
	})
	mux.HandleFunc("/v1/events/github", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			http.Error(w, "bad payload", http.StatusBadRequest)
			return
		}
		if err := webhooks.VerifyGitHub(os.Getenv("GITHUB_WEBHOOK_SECRET"), body, r.Header.Get("X-Hub-Signature-256")); err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		event, err := webhooks.NormalizeGitHub(r.Header.Get("X-GitHub-Event"), body)
		if err != nil {
			http.Error(w, "bad payload", http.StatusBadRequest)
			return
		}
		if repo, number, html, author, merged, ok := webhooks.PullRequestFrom(event); ok {
			if plane := controlPlane(); plane != nil {
				if err := plane.UpsertPullRequest(r.Context(), trigger.PullRequest{
					Repo: repo, Number: number, URL: html, AuthorKind: author, Merged: merged,
				}); err != nil {
					http.Error(w, err.Error(), http.StatusBadGateway)
					return
				}
			}
		}
		dispatchSource(w, r, engine, "github", event)
	})
	mux.HandleFunc("/v1/events/alertmanager", func(w http.ResponseWriter, r *http.Request) {
		body, err := readBody(w, r)
		if err != nil {
			return
		}
		secret := os.Getenv("ALERTMANAGER_WEBHOOK_SECRET")
		if secret == "" || webhooks.VerifyAlertmanager(secret, r.Header.Get("Authorization")) != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		event, err := webhooks.NormalizeAlertmanager(body)
		if err != nil {
			http.Error(w, "bad payload", http.StatusBadRequest)
			return
		}
		dispatchSource(w, r, engine, "alertmanager", event)
	})
	mux.HandleFunc("/v1/events/gitlab", func(w http.ResponseWriter, r *http.Request) {
		body, err := readBody(w, r)
		if err != nil {
			return
		}
		secret := os.Getenv("GITLAB_WEBHOOK_SECRET")
		if secret == "" || webhooks.VerifyGitLab(secret, r.Header.Get("X-Gitlab-Token")) != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		event, err := webhooks.NormalizeGitLab(body)
		if err != nil {
			http.Error(w, "bad payload", http.StatusBadRequest)
			return
		}
		dispatchSource(w, r, engine, "gitlab", event)
	})
	mux.HandleFunc("/v1/events/slack", func(w http.ResponseWriter, r *http.Request) {
		body, err := readBody(w, r)
		if err != nil {
			return
		}
		secret := os.Getenv("SLACK_SIGNING_SECRET")
		if secret == "" || webhooks.VerifySlack(secret, r.Header.Get("X-Slack-Request-Timestamp"), string(body), r.Header.Get("X-Slack-Signature"), time.Now()) != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		event, err := webhooks.NormalizeSlack(body)
		if err != nil {
			http.Error(w, "bad payload", http.StatusBadRequest)
			return
		}
		dispatchSource(w, r, engine, "slack", event)
	})
	addr := os.Getenv("LISTEN")
	if addr == "" {
		addr = ":8083"
	}
	server := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("trigger engine listening on %s", addr)
	log.Fatal(server.ListenAndServe())
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad payload", http.StatusBadRequest)
		return nil, err
	}
	return body, nil
}

func dispatchSource(w http.ResponseWriter, r *http.Request, engine *trigger.Engine, source string, event map[string]any) {
	results := make([]map[string]any, 0)
	for _, item := range engine.All() {
		if item.Source != "" && item.Source != source {
			continue
		}
		result, sessionID, err := trigger.Dispatch(r.Context(), engine, opener(), item.ID, event, time.Now().UTC())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		results = append(results, map[string]any{"matched": result.Matched, "sessionId": sessionID, "skipped": result.SkippedReason})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"event": event, "results": results})
}

func controlPlane() *trigger.HTTPControlPlane {
	base := os.Getenv("CONTROL_PLANE_URL")
	if base == "" {
		return nil
	}
	return &trigger.HTTPControlPlane{Base: base, Token: os.Getenv("INTERNAL_API_TOKEN")}
}

func opener() trigger.Opener {
	plane := controlPlane()
	if plane == nil {
		return nil
	}
	return plane
}
