package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/agent-platform/agent-platform/internal/llmgateway"
	"github.com/agent-platform/agent-platform/internal/policy"
)

func main() {
	set, err := policy.Load(env("CLASSES_FILE", "usecases/_policy/info-classes.yaml"), env("ALLOWLIST_FILE", "deploy/egress/allowlist.yaml"))
	if err != nil {
		log.Fatalf("policy: %v", err)
	}
	addr := env("LISTEN", ":8081")
	server := &http.Server{
		Addr: addr,
		Handler: &llmgateway.Server{
			Policy:        set,
			InternalToken: os.Getenv("INTERNAL_API_TOKEN"),
			LocalUpstream: os.Getenv("LOCAL_MODEL_UPSTREAM"),
			LocalMode:     os.Getenv("LOCAL_MODEL_MODE"),
			MaskInternal:  os.Getenv("MASK_PII") == "1",
		},
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("llm gateway listening on %s", addr)
	log.Fatal(server.ListenAndServe())
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
