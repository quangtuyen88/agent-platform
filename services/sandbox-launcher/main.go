package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/agent-platform/agent-platform/internal/launcher"
	"github.com/agent-platform/agent-platform/internal/sandbox"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/tools/clientcmd"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: sandbox-launcher <serve|render|apply|delete>")
	}
	switch os.Args[1] {
	case "serve":
		serve()
	case "render":
		obj := mustBuild(os.Args[2:])
		_, raw, err := sandbox.Build(obj)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Print(string(raw))
	case "apply":
		req := mustBuild(os.Args[2:])
		obj, _, err := sandbox.Build(req)
		if err != nil {
			log.Fatal(err)
		}
		client := kube()
		if err := sandbox.Apply(context.Background(), client, obj); err != nil {
			log.Fatal(err)
		}
		fmt.Println(sandbox.Name(req.SessionID))
	case "delete":
		fs := flag.NewFlagSet("delete", flag.ExitOnError)
		ns := fs.String("namespace", "sandboxes", "namespace")
		name := fs.String("name", "", "sandbox name")
		_ = fs.Parse(os.Args[2:])
		if *name == "" {
			log.Fatal("name is required")
		}
		if err := sandbox.Delete(context.Background(), kube(), *ns, *name); err != nil {
			log.Fatal(err)
		}
	default:
		log.Fatalf("unknown command %s", os.Args[1])
	}
}

func serve() {
	addr := ":8082"
	if value := os.Getenv("LISTEN"); value != "" {
		addr = value
	}
	server := &http.Server{
		Addr: addr,
		Handler: &launcher.Server{
			Applier:       kubeApplier{},
			InternalToken: os.Getenv("INTERNAL_API_TOKEN"),
			Defaults: launcher.CreateRequest{
				Namespace:        env("SANDBOX_NAMESPACE", "sandboxes"),
				Image:            env("WORKSPACE_IMAGE", "agent-platform/workspace-base:dev"),
				Runtime:          env("AGENT_RUNTIME", "fake"),
				RuntimeClassName: os.Getenv("RUNTIME_CLASS_NAME"),
				Relay:            env("EGRESS_RELAY", "sidecar"),
				ProxyServiceDNS:  env("EGRESS_PROXY_DNS", "egress-proxy.agent-platform.svc.cluster.local"),
				TTLSeconds:       14400,
			},
		},
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("sandbox launcher listening on %s", addr)
	log.Fatal(server.ListenAndServe())
}

type kubeApplier struct{}

func (kubeApplier) Apply(obj map[string]any) error {
	return sandbox.Apply(context.Background(), kube(), obj)
}

func (kubeApplier) Delete(namespace, name string) error {
	return sandbox.Delete(context.Background(), kube(), namespace, name)
}

func kube() dynamic.Interface {
	loading := clientcmd.NewDefaultClientConfigLoadingRules()
	cfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loading, &clientcmd.ConfigOverrides{}).ClientConfig()
	if err != nil {
		log.Fatalf("kubeconfig: %v", err)
	}
	client, err := dynamic.NewForConfig(cfg)
	if err != nil {
		log.Fatal(err)
	}
	return client
}

func mustBuild(args []string) sandbox.Request {
	fs := flag.NewFlagSet("sandbox", flag.ExitOnError)
	file := fs.String("file", "", "json request file")
	_ = fs.Parse(args)
	if *file == "" {
		log.Fatal("--file is required")
	}
	raw, err := os.ReadFile(*file)
	if err != nil {
		log.Fatal(err)
	}
	if err := launcher.RejectEnv(raw); err != nil {
		log.Fatal(err)
	}
	var body launcher.CreateRequest
	if err := json.Unmarshal(raw, &body); err != nil {
		log.Fatal(err)
	}
	return bodyAs(body)
}

func bodyAs(body launcher.CreateRequest) sandbox.Request {
	ttl := time.Duration(body.TTLSeconds) * time.Second
	return sandbox.Request{
		SessionID:        body.SessionID,
		Namespace:        body.Namespace,
		Repo:             body.Repo,
		Task:             body.Task,
		InfoClass:        body.InfoClass,
		Image:            body.Image,
		Runtime:          body.Runtime,
		RuntimeClassName: body.RuntimeClassName,
		TTL:              ttl,
		ProxyServiceDNS:  body.ProxyServiceDNS,
		Relay:            body.Relay,
		Resources:        body.Resources,
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
