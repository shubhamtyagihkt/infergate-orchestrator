// Package agent runs the tool loop: it asks the model for a turn, runs the
// tools it calls, gives it the results and repeats until it answers.
package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/gateway"
)

// Request is one chat request, as received on /v1/agent/chat.
type Request struct {
	Model           string            `json:"model"`
	Messages        []gateway.Message `json:"-"`
	Location        *Location         `json:"location"`
	Image           ImageOptions      `json:"image"`
	Temperature     *float64          `json:"temperature"`
	ReasoningEffort string            `json:"reasoning_effort"`
}

// Location is where the user is.
type Location struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

// ImageOptions are the user's settings for generated images. Zero values mean
// "not set".
type ImageOptions struct {
	Model string `json:"model"`
	Size  string `json:"size"`
	Seed  *int64 `json:"seed"`
}

// Tool is something the model can call.
type Tool interface {
	// Spec describes the tool.
	Spec() Spec
	// Run executes one call. The result is given to the model. An error is
	// given to the model too, so its message must be fit for it and the user.
	Run(ctx context.Context, call Call) (result string, err error)
}

// Spec describes a tool.
type Spec struct {
	gateway.Function
	// Once limits the tool to one successful call per request.
	Once bool
}

// Call is one invocation of a tool.
type Call struct {
	Arguments json.RawMessage // a JSON object, unless the model sent nonsense
	Request   *Request
	// Emit sends an event of the tool's own to the client.
	Emit func(event any)
}

// Chatter runs one model turn. *gateway.Client implements it.
type Chatter interface {
	Chat(ctx context.Context, req gateway.ChatRequest, onDelta func(gateway.Delta)) (gateway.Turn, error)
}

// Agent runs the tool loop.
type Agent struct {
	Chat  Chatter
	Tools []Tool
	// MaxSteps is the most model turns for one request. The last turn is
	// offered no tools, so that the model has to answer.
	MaxSteps int
}

// Run answers req, sending events to emit as they happen. It returns when the
// reply is complete, when the gateway fails or when ctx ends. It does not emit
// "error" or "done": the caller does, from the returned error.
func (a *Agent) Run(ctx context.Context, req *Request, emit func(event any)) error {
	messages := append([]gateway.Message(nil), req.Messages...)
	used := map[string]bool{} // Once tools that have succeeded

	for step := 1; ; step++ {
		turnReq := gateway.ChatRequest{
			Model:           req.Model,
			Messages:        messages,
			Temperature:     req.Temperature,
			ReasoningEffort: req.ReasoningEffort,
		}
		if step < a.MaxSteps {
			turnReq.Tools = a.definitions(used)
		}
		turn, err := a.Chat.Chat(ctx, turnReq, func(d gateway.Delta) {
			if d.Reasoning != "" {
				emit(Text{Type: "reasoning", Content: d.Reasoning})
			}
			if d.Content != "" {
				emit(Text{Type: "delta", Content: d.Content})
			}
		})
		if err != nil {
			return err
		}
		if len(turn.ToolCalls) == 0 {
			return nil
		}
		if step >= a.MaxSteps {
			return &gateway.Error{Code: "step_limit", Message: "the model kept calling tools and was stopped"}
		}

		assistant := gateway.Message{Role: "assistant", Content: turn.Content}
		results := make([]gateway.Message, 0, len(turn.ToolCalls))
		for _, tc := range turn.ToolCalls {
			result := a.call(ctx, req, tc, used, emit)
			if err := ctx.Err(); err != nil {
				return err
			}
			// Backends reject a history holding arguments that are not JSON.
			if !json.Valid([]byte(tc.Function.Arguments)) {
				tc.Function.Arguments = "{}"
			}
			assistant.ToolCalls = append(assistant.ToolCalls, tc)
			results = append(results, gateway.Message{Role: "tool", ToolCallID: tc.ID, Content: result})
		}
		messages = append(append(messages, assistant), results...)
	}
}

func (a *Agent) definitions(used map[string]bool) []gateway.Tool {
	var defs []gateway.Tool
	for _, t := range a.Tools {
		if s := t.Spec(); !used[s.Name] {
			defs = append(defs, gateway.Tool{Type: "function", Function: s.Function})
		}
	}
	return defs
}

// call runs one tool call and returns what to tell the model.
func (a *Agent) call(ctx context.Context, req *Request, tc gateway.ToolCall, used map[string]bool, emit func(any)) string {
	name := tc.Function.Name
	fail := func(msg string) string {
		emit(toolStatus(tc.ID, name, "error", msg))
		return "error: " + msg
	}
	var tool Tool
	var spec Spec
	for _, t := range a.Tools {
		if s := t.Spec(); s.Name == name {
			tool, spec = t, s
		}
	}
	if tool == nil {
		return fail(fmt.Sprintf("there is no tool named %q", name))
	}
	if used[name] {
		return fail(name + " can be used only once per reply")
	}
	args := json.RawMessage(tc.Function.Arguments)
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	emit(toolStatus(tc.ID, name, "running", ""))
	result, err := tool.Run(ctx, Call{Arguments: args, Request: req, Emit: emit})
	if err != nil {
		return fail(err.Error())
	}
	if spec.Once {
		used[name] = true
	}
	emit(toolStatus(tc.ID, name, "done", ""))
	return result
}
