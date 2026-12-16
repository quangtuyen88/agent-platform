package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/agent-platform/agent-platform/internal/credentials"
	"github.com/agent-platform/agent-platform/internal/egress"
	"github.com/agent-platform/agent-platform/internal/githubapp"
	"github.com/agent-platform/agent-platform/internal/policy"
	"github.com/agent-platform/agent-platform/internal/secrets"
)

func main() {
	classes := env("CLASSES_FILE", "usecases/_policy/info-classes.yaml")
	allow := env("ALLOWLIST_FILE", "deploy/egress/allowlist.yaml")
	set, err := policy.Load(classes, allow)
	if err != nil {
		log.Fatalf("policy: %v", err)
	}
	token := os.Getenv("GITHUB_TOKEN_FOR_PROXY")
	if token == "" && os.Getenv("EGRESS_STANDALONE") == "1" {
		buf := make([]byte, 24)
		if _, err := rand.Read(buf); err != nil {
			log.Fatal(err)
		}
		token = "ghu_mock_" + hex.EncodeToString(buf)
		log.Print("generated an in-process github token for standalone mode; it is not written to the sandbox")
	}
	var store secrets.Store
	switch os.Getenv("SECRET_BACKEND") {
	case "aws":
		awsStore, err := secrets.NewAWSStore(context.Background())
		if err != nil {
			log.Fatalf("secrets manager: %v", err)
		}
		store = awsStore
	default:
		store = secrets.Env{}
	}
	appID, _ := strconv.ParseInt(os.Getenv("GITHUB_APP_ID"), 10, 64)
	broker := &githubapp.Broker{
		AppID:        appID,
		ClientID:     os.Getenv("GITHUB_APP_CLIENT_ID"),
		ClientSecret: os.Getenv("GITHUB_APP_CLIENT_SECRET"),
		TokenURL:     env("GITHUB_TOKEN_URL", "https://github.com/login/oauth/access_token"),
		APIBase:      env("GITHUB_API_BASE", "https://api.github.com"),
	}
	if id := os.Getenv("GITHUB_APP_PRIVATE_KEY_SECRET_ID"); id != "" {
		pemText, err := store.Get(context.Background(), id)
		if err != nil {
			log.Fatalf("github app private key: %v", err)
		}
		key, err := githubapp.ParsePrivateKey(pemText)
		if err != nil {
			log.Fatalf("github app private key: %v", err)
		}
		broker.PrivateKey = key
	}
	if id := os.Getenv("GITHUB_APP_CLIENT_SECRET_ID"); id != "" {
		clientSecret, err := store.Get(context.Background(), id)
		if err != nil {
			log.Fatalf("github app client secret: %v", err)
		}
		broker.ClientSecret = clientSecret
	}
	resolver := &credentials.Resolver{
		Store:            store,
		MockGitHubToken:  token,
		MockAnthropicKey: os.Getenv("ANTHROPIC_KEY_FOR_PROXY"),
		Broker:           broker,
	}
	var control egress.ControlPlane
	if base := os.Getenv("CONTROL_PLANE_URL"); base != "" {
		control = &egress.HTTPControlPlane{BaseURL: base, Token: os.Getenv("INTERNAL_API_TOKEN")}
	}
	proxy := egress.New(egress.Config{
		Policy:             set,
		Resolver:           resolver,
		Control:            control,
		GitHubUpstream:     env("GITHUB_UPSTREAM", "https://api.github.com"),
		AnthropicUpstream:  env("ANTHROPIC_UPSTREAM", "https://api.anthropic.com"),
		LLMGatewayURL:      os.Getenv("LLM_GATEWAY_URL"),
		LocalModelUpstream: os.Getenv("LOCAL_MODEL_UPSTREAM"),
		InternalToken:      os.Getenv("INTERNAL_API_TOKEN"),
		Standalone:         os.Getenv("EGRESS_STANDALONE") == "1",
	})
	addr := env("LISTEN", ":8080")
	server := &http.Server{Addr: addr, Handler: proxy, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("egress proxy listening on %s standalone=%s", addr, os.Getenv("EGRESS_STANDALONE"))
	log.Fatal(server.ListenAndServe())
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
