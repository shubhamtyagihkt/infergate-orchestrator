package agent

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/gateway"
)

// script is a model that plays back turns and records what it was asked.
type script struct {
	turns []gateway.Turn
	seen  []gateway.ChatRequest
}

func (s *script) Chat(_ context.Context, req gateway.ChatRequest, onDelta func(gateway.Delta)) (gateway.Turn, error) {
	s.seen = append(s.seen, req)
	t := s.turns[min(len(s.seen), len(s.turns))-1]
	if t.Content != "" {
		onDelta(gateway.Delta{Content: t.Content})
	}
	return t, nil
}

type fakeTool struct {
	once bool
	err  error
	ran  []string
}

func (f *fakeTool) Spec() Spec {
	return Spec{Function: gateway.Function{Name: "fake"}, Once: f.once}
}

func (f *fakeTool) Run(_ context.Context, c Call) (string, error) {
	f.ran = append(f.ran, string(c.Arguments))
	return "ok", f.err
}

func toolTurn(name, args string) gateway.Turn {
	return gateway.Turn{ToolCalls: []gateway.ToolCall{{ID: "call_1", Type: "function", Function: gateway.FunctionCall{Name: name, Arguments: args}}}}
}

func run(t *testing.T, a *Agent) ([]any, error) {
	t.Helper()
	var events []any
	err := a.Run(context.Background(), &Request{Model: "m", Messages: []gateway.Message{{Role: "user", Content: "hi"}}},
		func(e any) { events = append(events, e) })
	return events, err
}

func TestRunToolThenAnswer(t *testing.T) {
	model := &script{turns: []gateway.Turn{toolTurn("fake", `{"a":1}`), {Content: "done"}}}
	tool := &fakeTool{}
	events, err := run(t, &Agent{Chat: model, Tools: []Tool{tool}, MaxSteps: 3})
	if err != nil {
		t.Fatal(err)
	}
	want := []any{
		toolStatus("call_1", "fake", "running", ""),
		toolStatus("call_1", "fake", "done", ""),
		Text{Type: "delta", Content: "done"},
	}
	if !reflect.DeepEqual(events, want) {
		t.Errorf("events = %+v", events)
	}
	if !reflect.DeepEqual(tool.ran, []string{`{"a":1}`}) {
		t.Errorf("tool ran with %v", tool.ran)
	}
	history := model.seen[1].Messages
	if len(history) != 3 || history[1].ToolCalls[0].ID != "call_1" || history[2].Role != "tool" ||
		history[2].ToolCallID != "call_1" || history[2].Content != "ok" {
		t.Errorf("history = %+v", history)
	}
}

func TestRunToolErrorsGoToModel(t *testing.T) {
	tests := []struct {
		name string
		turn gateway.Turn
		want string
	}{
		{"tool fails", toolTurn("fake", ""), "error: broken"},
		{"unknown tool", toolTurn("nope", "{bad"), `error: there is no tool named "nope"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := &script{turns: []gateway.Turn{tt.turn, {Content: "sorry"}}}
			events, err := run(t, &Agent{Chat: model, Tools: []Tool{&fakeTool{err: errors.New("broken")}}, MaxSteps: 3})
			if err != nil {
				t.Fatal(err)
			}
			last := events[len(events)-2].(ToolStatus)
			if last.Status != "error" || "error: "+last.Message != tt.want {
				t.Errorf("status = %+v", last)
			}
			history := model.seen[1].Messages
			if history[2].Content != tt.want {
				t.Errorf("result = %q, want %q", history[2].Content, tt.want)
			}
			if !json.Valid([]byte(history[1].ToolCalls[0].Function.Arguments)) && history[1].ToolCalls[0].Function.Arguments != "" {
				t.Errorf("invalid arguments sent back: %q", history[1].ToolCalls[0].Function.Arguments)
			}
		})
	}
}

func TestRunOnce(t *testing.T) {
	model := &script{turns: []gateway.Turn{toolTurn("fake", "{}"), toolTurn("fake", "{}"), {Content: "x"}}}
	tool := &fakeTool{once: true}
	if _, err := run(t, &Agent{Chat: model, Tools: []Tool{tool}, MaxSteps: 5}); err != nil {
		t.Fatal(err)
	}
	if len(tool.ran) != 1 {
		t.Errorf("ran %d times, want 1", len(tool.ran))
	}
	if len(model.seen[0].Tools) != 1 || len(model.seen[1].Tools) != 0 {
		t.Errorf("tools offered: %d then %d", len(model.seen[0].Tools), len(model.seen[1].Tools))
	}
}

func TestRunStepLimit(t *testing.T) {
	model := &script{turns: []gateway.Turn{toolTurn("fake", "{}")}}
	tool := &fakeTool{}
	_, err := run(t, &Agent{Chat: model, Tools: []Tool{tool}, MaxSteps: 3})
	var e *gateway.Error
	if !errors.As(err, &e) || e.Code != "step_limit" {
		t.Fatalf("err = %v", err)
	}
	if len(model.seen) != 3 || len(tool.ran) != 2 || len(model.seen[2].Tools) != 0 {
		t.Errorf("%d turns, %d runs, %d tools on the last turn", len(model.seen), len(tool.ran), len(model.seen[2].Tools))
	}
}

type cancellingTool struct{ cancel context.CancelFunc }

func (c cancellingTool) Spec() Spec { return Spec{Function: gateway.Function{Name: "fake"}} }
func (c cancellingTool) Run(context.Context, Call) (string, error) {
	c.cancel()
	return "", context.Canceled
}

func TestRunStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	model := &script{turns: []gateway.Turn{toolTurn("fake", "{}")}}
	a := &Agent{Chat: model, Tools: []Tool{cancellingTool{cancel}}, MaxSteps: 5}
	err := a.Run(ctx, &Request{Model: "m"}, func(any) {})
	if !errors.Is(err, context.Canceled) || len(model.seen) != 1 {
		t.Errorf("err = %v after %d turns", err, len(model.seen))
	}
}
