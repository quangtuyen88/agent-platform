// Package trigger evaluates CEL filters, launch limits, and the loop guard.
package trigger

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/cel-go/cel"
)

// Trigger is the saved configuration: event, filter, and action.
type Trigger struct {
	ID            string
	Name          string
	Kind          string
	Source        string
	EventType     string
	CEL           string
	Cron          string
	AgentID       string
	PrincipalID   string
	LaunchLimit   int
	LaunchWindow  time.Duration
	Enabled       bool
	PlatformLogin string
	SampleEvent   map[string]any
	Repo          string
	Task          string
	InfoClass     string
}

// Result is one evaluation.
type Result struct {
	Matched       bool
	SkippedReason string
	SessionNeeded bool
}

// Run is an audit row for a trigger evaluation.
type Run struct {
	TriggerID     string
	Matched       bool
	SkippedReason string
	At            time.Time
}

// Engine stores triggers and recent launches.
type Engine struct {
	mu       sync.Mutex
	env      *cel.Env
	triggers map[string]Trigger
	runs     []Run
}

// New compiles the CEL environment used for every filter.
func New() (*Engine, error) {
	env, err := cel.NewEnv(cel.Variable("event", cel.DynType))
	if err != nil {
		return nil, err
	}
	return &Engine{env: env, triggers: map[string]Trigger{}}, nil
}

// Validate compiles a filter. An invalid expression cannot be saved.
func (e *Engine) Validate(expression string) error {
	expression = strings.TrimSpace(expression)
	if expression == "" {
		return fmt.Errorf("cel filter is empty")
	}
	ast, iss := e.env.Compile(expression)
	if iss != nil && iss.Err() != nil {
		return fmt.Errorf("cel: %w", iss.Err())
	}
	if _, err := e.env.Program(ast); err != nil {
		return err
	}
	return nil
}

// Test runs a filter against one sample event and does not count a launch.
func (e *Engine) Test(expression string, event map[string]any) (bool, error) {
	if err := e.Validate(expression); err != nil {
		return false, err
	}
	return e.eval(expression, event)
}

// Save rejects a disabled-looking or invalid trigger and does not keep it.
func (e *Engine) Save(item Trigger) error {
	if strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.AgentID) == "" || strings.TrimSpace(item.PrincipalID) == "" {
		return fmt.Errorf("id, agent, and principal are required")
	}
	switch item.Kind {
	case "event":
		if err := e.Validate(item.CEL); err != nil {
			return err
		}
	case "schedule":
		if _, err := CronMatches(item.Cron, time.Now().UTC()); err != nil {
			return err
		}
	default:
		return fmt.Errorf("kind must be event or schedule")
	}
	if item.PlatformLogin == "" {
		item.PlatformLogin = "agent-platform[bot]"
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.triggers[item.ID] = item
	return nil
}

// All returns the saved triggers.
func (e *Engine) All() []Trigger {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Trigger, 0, len(e.triggers))
	for _, item := range e.triggers {
		out = append(out, item)
	}
	return out
}

// Get returns a saved trigger.
func (e *Engine) Get(id string) (Trigger, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	item, ok := e.triggers[id]
	return item, ok
}

// Handle applies the loop guard, the CEL filter, and the launch limit.
func (e *Engine) Handle(id string, event map[string]any, now time.Time) (Result, error) {
	e.mu.Lock()
	item, ok := e.triggers[id]
	e.mu.Unlock()
	if !ok {
		return Result{}, fmt.Errorf("trigger not found")
	}
	if !item.Enabled {
		return e.skip(item.ID, now, "disabled"), nil
	}
	if item.Kind == "schedule" {
		due, err := CronMatches(item.Cron, now)
		if err != nil {
			return Result{}, err
		}
		if !due {
			return e.skip(item.ID, now, "not_due"), nil
		}
	}
	if platformGenerated(event, item.PlatformLogin) {
		return e.skip(item.ID, now, "loop_guard"), nil
	}
	if item.Kind == "event" && item.EventType != "" {
		if got, _ := event["type"].(string); got != item.EventType && got != item.Source+"."+item.EventType {
			return e.skip(item.ID, now, "event_type"), nil
		}
	}
	if item.CEL != "" {
		matched, err := e.eval(item.CEL, event)
		if err != nil {
			return Result{}, err
		}
		if !matched {
			return e.skip(item.ID, now, "filter"), nil
		}
	}
	if item.LaunchLimit > 0 && e.recentLaunches(item.ID, now, item.LaunchWindow) >= item.LaunchLimit {
		return e.skip(item.ID, now, "launch_limit"), nil
	}
	e.mu.Lock()
	e.runs = append(e.runs, Run{TriggerID: item.ID, Matched: true, At: now})
	e.mu.Unlock()
	return Result{Matched: true, SessionNeeded: true}, nil
}

func (e *Engine) skip(id string, now time.Time, reason string) Result {
	e.mu.Lock()
	e.runs = append(e.runs, Run{TriggerID: id, Matched: false, SkippedReason: reason, At: now})
	e.mu.Unlock()
	return Result{SkippedReason: reason}
}

func (e *Engine) recentLaunches(id string, now time.Time, window time.Duration) int {
	if window <= 0 {
		window = 24 * time.Hour
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	count := 0
	for _, run := range e.runs {
		if run.TriggerID == id && run.Matched && now.Sub(run.At) <= window {
			count++
		}
	}
	return count
}

func (e *Engine) eval(expression string, event map[string]any) (bool, error) {
	ast, iss := e.env.Compile(expression)
	if iss != nil && iss.Err() != nil {
		return false, iss.Err()
	}
	prog, err := e.env.Program(ast)
	if err != nil {
		return false, err
	}
	out, _, err := prog.Eval(map[string]any{"event": event})
	if err != nil {
		return false, err
	}
	matched, ok := out.Value().(bool)
	if !ok {
		return false, fmt.Errorf("cel filter must return a bool")
	}
	return matched, nil
}

func platformGenerated(event map[string]any, login string) bool {
	if generated, ok := event["platform_generated"].(bool); ok && generated {
		return true
	}
	sender, _ := event["sender"].(map[string]any)
	if sender == nil {
		return false
	}
	got, _ := sender["login"].(string)
	return got != "" && got == login
}
