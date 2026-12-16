package trigger

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// OpenRequest is the control-plane call that starts one triggered session.
type OpenRequest struct {
	PrincipalName string
	AgentName     string
	Repo          string
	Task          string
	InfoClass     string
	TriggerSource string
	TriggerID     string
}

// Opener starts a session. The trigger engine does not keep the session itself.
type Opener interface {
	Open(ctx context.Context, req OpenRequest) (string, error)
}

// PullRequest is one webhook-synced pull request.
type PullRequest struct {
	Repo       string
	Number     int
	URL        string
	AuthorKind string
	Merged     bool
}

// Recorder stores a webhook pull request.
type Recorder interface {
	UpsertPullRequest(ctx context.Context, pr PullRequest) error
}

// Dispatch evaluates one trigger and, on a match, opens a session.
func Dispatch(ctx context.Context, engine *Engine, opener Opener, id string, event map[string]any, now time.Time) (Result, string, error) {
	result, err := engine.Handle(id, event, now)
	if err != nil || !result.SessionNeeded {
		return result, "", err
	}
	if opener == nil {
		return result, "", fmt.Errorf("session opener is not configured")
	}
	item, ok := engine.Get(id)
	if !ok {
		return result, "", fmt.Errorf("trigger not found")
	}
	repo := item.Repo
	if repo == "" {
		repo = repoFrom(event)
	}
	if repo == "" {
		repo = "acme/docs"
	}
	task := strings.TrimSpace(item.Task)
	if task == "" {
		task = "triggered session"
	}
	source := "event"
	if item.Kind == "schedule" {
		source = "schedule"
	}
	sessionID, err := opener.Open(ctx, OpenRequest{
		PrincipalName: item.PrincipalID,
		AgentName:     item.AgentID,
		Repo:          repo,
		Task:          task,
		InfoClass:     item.InfoClass,
		TriggerSource: source,
		TriggerID:     item.ID,
	})
	return result, sessionID, err
}

// Tick runs every due schedule and opens a session for each match.
func Tick(ctx context.Context, engine *Engine, opener Opener, now time.Time) []map[string]any {
	out := []map[string]any{}
	for _, item := range engine.All() {
		if item.Kind != "schedule" {
			continue
		}
		result, sessionID, err := Dispatch(ctx, engine, opener, item.ID, map[string]any{}, now)
		row := map[string]any{
			"id":            item.ID,
			"matched":       result.Matched,
			"sessionNeeded": result.SessionNeeded,
			"sessionId":     sessionID,
			"skipped":       result.SkippedReason,
		}
		if err != nil {
			row["error"] = err.Error()
		}
		out = append(out, row)
	}
	return out
}

func repoFrom(event map[string]any) string {
	repo, _ := event["repository"].(map[string]any)
	if repo == nil {
		return ""
	}
	name, _ := repo["full_name"].(string)
	return name
}

// HTTPControlPlane opens sessions and records pull requests on the web API.
type HTTPControlPlane struct {
	Base   string
	Token  string
	Client *http.Client
}

func (h HTTPControlPlane) Open(ctx context.Context, req OpenRequest) (string, error) {
	var payload struct {
		ID string `json:"id"`
	}
	if err := h.post(ctx, "/api/internal/sessions/open", map[string]string{
		"principalName": req.PrincipalName,
		"agentName":     req.AgentName,
		"repo":          req.Repo,
		"task":          req.Task,
		"infoClass":     req.InfoClass,
		"triggerSource": req.TriggerSource,
		"triggerId":     req.TriggerID,
	}, &payload); err != nil {
		return "", err
	}
	if payload.ID == "" {
		return "", fmt.Errorf("control plane did not return a session id")
	}
	return payload.ID, nil
}

func (h HTTPControlPlane) UpsertPullRequest(ctx context.Context, pr PullRequest) error {
	return h.post(ctx, "/api/internal/pull-requests", map[string]any{
		"repo":       pr.Repo,
		"number":     pr.Number,
		"url":        pr.URL,
		"authorKind": pr.AuthorKind,
		"merged":     pr.Merged,
	}, nil)
}

func (h HTTPControlPlane) post(ctx context.Context, path string, body any, dest any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	client := h.Client
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(h.Base, "/")+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+h.Token)
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	resp, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		return fmt.Errorf("control plane %s: %s", path, strings.TrimSpace(string(resp)))
	}
	if dest != nil && len(resp) > 0 {
		return json.Unmarshal(resp, dest)
	}
	return nil
}
