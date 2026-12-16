// Command mock-github records pull-request creates for local and kind tests.
// It requires the bearer token injected into the egress proxy, not the sandbox.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type pull struct {
	Owner  string `json:"owner"`
	Repo   string `json:"repo"`
	Title  string `json:"title"`
	Head   string `json:"head"`
	Base   string `json:"base"`
	Body   string `json:"body"`
	Number int    `json:"number"`
	URL    string `json:"html_url"`
	Auth   string `json:"-"`
}

type server struct {
	mu       sync.Mutex
	items    []pull
	expected string
}

func main() {
	s := &server{expected: os.Getenv("EXPECTED_GITHUB_TOKEN")}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/__test/pulls", s.list)
	mux.HandleFunc("/repos/", s.createPull)
	addr := ":8080"
	if value := os.Getenv("LISTEN"); value != "" {
		addr = value
	}
	log.Printf("mock github listening on %s", addr)
	log.Fatal((&http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}).ListenAndServe())
}

func (s *server) createPull(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/pulls") {
		http.NotFound(w, r)
		return
	}
	auth := r.Header.Get("Authorization")
	if s.expected != "" && auth != "Bearer "+s.expected {
		http.Error(w, "bad token", http.StatusUnauthorized)
		return
	}
	if s.expected == "" && !strings.HasPrefix(auth, "Bearer ") {
		http.Error(w, "missing token", http.StatusUnauthorized)
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 4 || parts[0] != "repos" {
		http.NotFound(w, r)
		return
	}
	var body struct {
		Title string `json:"title"`
		Head  string `json:"head"`
		Base  string `json:"base"`
		Body  string `json:"body"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	item := pull{
		Owner: parts[1], Repo: parts[2], Title: body.Title, Head: body.Head, Base: body.Base, Body: body.Body,
		Number: len(s.items) + 1,
	}
	item.URL = "http://mock-github/" + item.Owner + "/" + item.Repo + "/pull/" + itoa(item.Number)
	s.items = append(s.items, item)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"number":   item.Number,
		"html_url": item.URL,
		"head":     map[string]string{"ref": item.Head},
		"base":     map[string]string{"ref": item.Base},
		"title":    item.Title,
	})
}

func (s *server) list(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.items)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
