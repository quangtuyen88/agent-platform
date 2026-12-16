// Package webhooks verifies inbound signatures and normalizes provider payloads.
package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Event is the shape the trigger engine evaluates.
type Event struct {
	Source            string         `json:"source"`
	Type              string         `json:"type"`
	Delivery          string         `json:"delivery"`
	Payload           map[string]any `json:"payload"`
	PlatformGenerated bool           `json:"platform_generated"`
}

// VerifyGitHub checks X-Hub-Signature-256 over the raw body.
func VerifyGitHub(secret string, body []byte, header string) error {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(expected), []byte(header)) != 1 {
		return fmt.Errorf("github signature mismatch")
	}
	return nil
}

// VerifySlack checks the v0 HMAC and rejects timestamps older than five minutes.
func VerifySlack(secret, timestamp, body, header string, now time.Time) error {
	sec, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return fmt.Errorf("slack timestamp")
	}
	if now.Sub(time.Unix(sec, 0)) > 5*time.Minute || time.Unix(sec, 0).Sub(now) > time.Minute {
		return fmt.Errorf("slack timestamp expired")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("v0:" + timestamp + ":" + body))
	expected := "v0=" + hex.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(expected), []byte(header)) != 1 {
		return fmt.Errorf("slack signature mismatch")
	}
	return nil
}

// VerifyGitLab compares X-Gitlab-Token in constant time.
func VerifyGitLab(secret, header string) error {
	if subtle.ConstantTimeCompare([]byte(secret), []byte(header)) != 1 {
		return fmt.Errorf("gitlab token mismatch")
	}
	return nil
}

// VerifyAlertmanager accepts a bearer token of the same length.
func VerifyAlertmanager(secret, header string) error {
	token := strings.TrimPrefix(header, "Bearer ")
	if subtle.ConstantTimeCompare([]byte(secret), []byte(token)) != 1 {
		return fmt.Errorf("alertmanager token mismatch")
	}
	return nil
}

// NormalizeGitHub flattens an issue or workflow event into the CEL document.
func NormalizeGitHub(eventName string, body []byte) (map[string]any, error) {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	sender, _ := payload["sender"].(map[string]any)
	repo, _ := payload["repository"].(map[string]any)
	label, _ := payload["label"].(map[string]any)
	login, _ := sender["login"].(string)
	return map[string]any{
		"source":             "github",
		"type":               eventName,
		"sender":             sender,
		"repository":         repo,
		"label":              label,
		"platform_generated": strings.HasSuffix(login, "[bot]") && strings.Contains(login, "agent-platform"),
	}, nil
}
