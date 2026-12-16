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
	action, _ := payload["action"].(string)
	eventType := eventName
	if action != "" && !strings.Contains(eventName, ".") {
		eventType = eventName + "." + action
	}
	event := map[string]any{
		"source":             "github",
		"type":               eventType,
		"sender":             sender,
		"repository":         repo,
		"label":              label,
		"platform_generated": strings.HasSuffix(login, "[bot]") && strings.Contains(login, "agent-platform"),
	}
	if pr, ok := payload["pull_request"].(map[string]any); ok {
		author, _ := pr["user"].(map[string]any)
		authorLogin, _ := author["login"].(string)
		if authorLogin == "" {
			authorLogin = login
		}
		html, _ := pr["html_url"].(string)
		merged, _ := pr["merged"].(bool)
		event["pull_request"] = map[string]any{
			"number":      asInt(pr["number"]),
			"html_url":    html,
			"merged":      merged,
			"author_kind": AuthorKind(authorLogin),
		}
	}
	return event, nil
}

// AuthorKind classifies a GitHub login for the pull-request table.
func AuthorKind(login string) string {
	if strings.HasSuffix(login, "[bot]") {
		if strings.Contains(login, "agent-platform") {
			return "agent"
		}
		return "bot"
	}
	return "human"
}

// PullRequestFrom reads a normalized GitHub pull request.
func PullRequestFrom(event map[string]any) (repo string, number int, html string, author string, merged bool, ok bool) {
	pr, _ := event["pull_request"].(map[string]any)
	repository, _ := event["repository"].(map[string]any)
	if pr == nil || repository == nil {
		return "", 0, "", "", false, false
	}
	repo, _ = repository["full_name"].(string)
	number = asInt(pr["number"])
	html, _ = pr["html_url"].(string)
	author, _ = pr["author_kind"].(string)
	merged, _ = pr["merged"].(bool)
	if repo == "" || number <= 0 || author == "" {
		return "", 0, "", "", false, false
	}
	return repo, number, html, author, merged, true
}

// NormalizeAlertmanager maps a webhook body onto the CEL document alert patrol uses.
func NormalizeAlertmanager(body []byte) (map[string]any, error) {
	var payload struct {
		Status string `json:"status"`
		Alerts []struct {
			Status string         `json:"status"`
			Labels map[string]any `json:"labels"`
		} `json:"alerts"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	status := payload.Status
	labels := map[string]any{}
	if len(payload.Alerts) > 0 {
		if payload.Alerts[0].Status != "" {
			status = payload.Alerts[0].Status
		}
		if payload.Alerts[0].Labels != nil {
			labels = payload.Alerts[0].Labels
		}
	}
	if status == "" {
		status = "firing"
	}
	return map[string]any{"source": "alertmanager", "type": status, "commonLabels": labels}, nil
}

// NormalizeGitLab keeps the object kind for a saved GitLab trigger.
func NormalizeGitLab(body []byte) (map[string]any, error) {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	kind, _ := payload["object_kind"].(string)
	return map[string]any{"source": "gitlab", "type": kind}, nil
}

// NormalizeSlack keeps the inner event type for a saved Slack trigger.
func NormalizeSlack(body []byte) (map[string]any, error) {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	inner, _ := payload["event"].(map[string]any)
	kind, _ := inner["type"].(string)
	return map[string]any{"source": "slack", "type": kind}, nil
}

func asInt(value any) int {
	switch n := value.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}
