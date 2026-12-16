package trigger

import (
	"testing"
	"time"
)

func TestInvalidCELCannotBeSaved(t *testing.T) {
	engine, err := New()
	if err != nil {
		t.Fatal(err)
	}
	bad := Trigger{ID: "t", Kind: "event", AgentID: "a", PrincipalID: "p", CEL: "event.??"}
	if err := engine.Save(bad); err == nil {
		t.Fatal("invalid cel was saved")
	}
	if _, ok := engine.Get("t"); ok {
		t.Fatal("invalid trigger must not be stored")
	}
	sample := map[string]any{
		"type":       "issues.labeled",
		"label":      map[string]any{"name": "flaky-test"},
		"sender":     map[string]any{"type": "User", "login": "ada"},
		"repository": map[string]any{"full_name": "org/service-a"},
	}
	expr := `event.label.name == "flaky-test" && event.sender.type != "Bot" && event.repository.full_name in ["org/service-a", "org/service-b"]`
	matched, err := engine.Test(expr, sample)
	if err != nil || !matched {
		t.Fatal(matched, err)
	}
	sample["label"] = map[string]any{"name": "bug"}
	matched, err = engine.Test(expr, sample)
	if err != nil || matched {
		t.Fatal(matched, err)
	}
}

func TestLoopGuardAndLaunchLimit(t *testing.T) {
	engine, err := New()
	if err != nil {
		t.Fatal(err)
	}
	item := Trigger{
		ID: "flaky", Kind: "event", Source: "github", EventType: "issues.labeled",
		CEL: `event.label.name == "flaky-test"`, AgentID: "agent", PrincipalID: "sa",
		LaunchLimit: 1, LaunchWindow: time.Hour, Enabled: true, PlatformLogin: "agent-platform[bot]",
	}
	if err := engine.Save(item); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	event := map[string]any{
		"type":   "issues.labeled",
		"label":  map[string]any{"name": "flaky-test"},
		"sender": map[string]any{"login": "ada"},
	}
	first, err := engine.Handle("flaky", event, now)
	if err != nil || !first.SessionNeeded {
		t.Fatal(first, err)
	}
	second, err := engine.Handle("flaky", event, now.Add(time.Minute))
	if err != nil || second.SkippedReason != "launch_limit" {
		t.Fatal(second, err)
	}
	loop := map[string]any{
		"type":   "issues.labeled",
		"label":  map[string]any{"name": "flaky-test"},
		"sender": map[string]any{"login": "agent-platform[bot]"},
	}
	skipped, err := engine.Handle("flaky", loop, now)
	if err != nil || skipped.SkippedReason != "loop_guard" {
		t.Fatal(skipped, err)
	}
}

func TestScheduleFiresOnTheMinute(t *testing.T) {
	engine, err := New()
	if err != nil {
		t.Fatal(err)
	}
	item := Trigger{ID: "minutes", Kind: "schedule", Cron: "0 9 * * 1", AgentID: "agent", PrincipalID: "sa", Enabled: true}
	if err := engine.Save(item); err != nil {
		t.Fatal(err)
	}
	monday := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC) // Monday
	due, err := engine.Handle("minutes", map[string]any{}, monday)
	if err != nil || !due.Matched {
		t.Fatal(due, err)
	}
	later, err := engine.Handle("minutes", map[string]any{}, monday.Add(time.Hour))
	if err != nil || later.SkippedReason != "not_due" {
		t.Fatal(later, err)
	}
	if err := engine.Save(Trigger{ID: "bad", Kind: "schedule", Cron: "not a cron", AgentID: "a", PrincipalID: "p"}); err == nil {
		t.Fatal("bad cron saved")
	}
}
