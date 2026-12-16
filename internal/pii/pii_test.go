package pii

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLocalMaskRestoresAndDropsTheOriginal(t *testing.T) {
	masked, vault, err := Local{}.Mask(context.Background(), "mail ada@example.com about 123-45-6789")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(masked, "ada@example.com") || strings.Contains(masked, "123-45-6789") {
		t.Fatal(masked)
	}
	if !strings.Contains(masked, "<PII:") {
		t.Fatal(masked)
	}
	restored := Restore(masked, vault)
	if !strings.Contains(restored, "ada@example.com") || !strings.Contains(restored, "123-45-6789") {
		t.Fatal(restored)
	}
}

func TestPresidioSpansAreTokenized(t *testing.T) {
	const text = "contact ada@example.com"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/analyze" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"entity_type":"EMAIL_ADDRESS","start":8,"end":23,"score":0.9}]`))
	}))
	defer srv.Close()
	masked, vault, err := (Presidio{BaseURL: srv.URL}).Mask(context.Background(), text)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(masked, "ada@example.com") {
		t.Fatal(masked)
	}
	if Restore(masked, vault) != text {
		t.Fatal(Restore(masked, vault))
	}
}
