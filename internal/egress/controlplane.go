package egress

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// HTTPControlPlane calls the platform API. The response carries secret refs, never secret values.
type HTTPControlPlane struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

// Authorize implements ControlPlane.
func (c *HTTPControlPlane) Authorize(ctx context.Context, sessionID, host, method, path string, port int) (Authz, error) {
	payload, err := json.Marshal(map[string]any{
		"session_id": sessionID,
		"host":       host,
		"method":     method,
		"path":       path,
		"port":       port,
	})
	if err != nil {
		return Authz{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/internal/egress/authorize", bytes.NewReader(payload))
	if err != nil {
		return Authz{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return Authz{}, err
	}
	defer res.Body.Close()
	var authz Authz
	if err := json.NewDecoder(res.Body).Decode(&authz); err != nil {
		return Authz{}, err
	}
	if res.StatusCode >= 300 && authz.Reason == "" {
		return Authz{}, fmt.Errorf("authorize status %d", res.StatusCode)
	}
	return authz, nil
}
