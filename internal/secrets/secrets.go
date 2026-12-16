// Package secrets loads credential material for the egress proxy.
// Sandboxes never import this package. Callers must not log return values.
package secrets

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// Store fetches a secret by reference. References are not secret values.
type Store interface {
	Get(ctx context.Context, ref string) (string, error)
}

// Map is an in-memory store for tests.
type Map struct {
	Values map[string]string
}

// Get implements Store.
func (m Map) Get(_ context.Context, ref string) (string, error) {
	value, ok := m.Values[ref]
	if !ok {
		return "", fmt.Errorf("secret ref %q is not loaded", ref)
	}
	return value, nil
}

// Env reads refs of the form env:VAR. The variable must be set on the proxy
// process. This backend is for local development.
type Env struct{}

// Get implements Store.
func (Env) Get(_ context.Context, ref string) (string, error) {
	name, ok := strings.CutPrefix(ref, "env:")
	if !ok || name == "" {
		return "", fmt.Errorf("env store expects env:VAR, got %q", ref)
	}
	value := os.Getenv(name)
	if value == "" {
		return "", fmt.Errorf("environment variable %s is empty", name)
	}
	return value, nil
}
