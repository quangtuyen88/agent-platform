package main

import (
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
		results := make([]trigger.Result, 0)
		for _, item := range engine.All() {
			if item.Source != "" && item.Source != "github" {
				continue
			}
			result, err := engine.Handle(item.ID, event, time.Now().UTC())
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			results = append(results, result)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"event": event, "results": results})
	})
	addr := os.Getenv("LISTEN")
	if addr == "" {
		addr = ":8083"
	}
	server := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("trigger engine listening on %s", addr)
	log.Fatal(server.ListenAndServe())
}
