package audit

import (
	"context"
	"testing"
)

func TestSanitizeDropsTokens(t *testing.T) {
	cleaned := Sanitize(map[string]any{
		"host":          "api.github.com",
		"authorization": "Bearer ghu_supersecret",
		"note":          "contains ghu_supersecret",
		"ttl_seconds":   900,
	})
	if _, ok := cleaned["authorization"]; ok {
		t.Fatal("authorization key kept")
	}
	if _, ok := cleaned["note"]; ok {
		t.Fatal("secret-looking note kept")
	}
	if cleaned["host"] != "api.github.com" {
		t.Fatal(cleaned)
	}
	mem := NewMemory()
	if err := mem.Write(context.Background(), Event{
		Action:   "egress.allow",
		Decision: "allow",
		Detail:   map[string]any{"token": "ghu_supersecret", "host": "api.github.com"},
	}); err != nil {
		t.Fatal(err)
	}
	ev := mem.Events()
	if len(ev) != 1 {
		t.Fatal(len(ev))
	}
	if _, ok := ev[0].Detail["token"]; ok {
		t.Fatal("token stored in audit")
	}
}
