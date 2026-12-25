package gateway

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Message is one chat message in the OpenAI format.
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

// ToolCall is a model's request to run a tool.
type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}

// FunctionCall names the tool and carries its arguments as JSON text.
type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// Tool describes a tool to the model.
type Tool struct {
	Type     string   `json:"type"`
	Function Function `json:"function"`
}

// Function is a tool's name, purpose and JSON Schema parameters.
type Function struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// ChatRequest is one model turn.
type ChatRequest struct {
	Model           string    `json:"model"`
	Messages        []Message `json:"messages"`
	Tools           []Tool    `json:"tools,omitempty"`
	Temperature     *float64  `json:"temperature,omitempty"`
	ReasoningEffort string    `json:"reasoning_effort,omitempty"`
}

// Turn is what the model produced in one turn.
type Turn struct {
	Content   string
	ToolCalls []ToolCall
}

// Delta is a fragment of the reply as it is generated. One field is set.
type Delta struct {
	Content   string
	Reasoning string
}

// Chat runs one streamed model turn. onDelta is called for each fragment of
// text as it arrives; tool calls are reassembled and returned in the Turn.
func (c *Client) Chat(ctx context.Context, req ChatRequest, onDelta func(Delta)) (Turn, error) {
	resp, err := c.post(ctx, "/v1/chat/completions", struct {
		ChatRequest
		Stream bool `json:"stream"`
	}{req, true})
	if err != nil {
		return Turn{}, err
	}
	defer resp.Body.Close()
	turn, err := readStream(resp.Body, onDelta)
	if err != nil && ctx.Err() != nil {
		return Turn{}, ctx.Err()
	}
	return turn, err
}

type chunk struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Delta        struct {
			Content          string         `json:"content"`
			Reasoning        string         `json:"reasoning"`         // Ollama
			ReasoningContent string         `json:"reasoning_content"` // llama.cpp
			ToolCalls        []toolFragment `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
	Error *errorDetail `json:"error"`
}

type toolFragment struct {
	Index    int          `json:"index"`
	ID       string       `json:"id"`
	Function FunctionCall `json:"function"`
}

func streamError(msg string) *Error {
	return &Error{Status: http.StatusBadGateway, Code: "backend_stream_error", Message: msg}
}

// readStream reads the Server-Sent Events of a chat completion.
func readStream(r io.Reader, onDelta func(Delta)) (Turn, error) {
	var content strings.Builder
	var calls assembler
	finished := false
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadBytes('\n')
		if data, ok := bytes.CutPrefix(bytes.TrimSpace(line), []byte("data:")); ok {
			data = bytes.TrimSpace(data)
			if string(data) == "[DONE]" {
				finished = true
				break
			}
			var c chunk
			if jerr := json.Unmarshal(data, &c); jerr != nil {
				return Turn{}, streamError("the model stream sent an unreadable event")
			}
			if c.Error != nil {
				return Turn{}, streamError(c.Error.Message)
			}
			for _, ch := range c.Choices {
				if ch.FinishReason != "" {
					finished = true
				}
				d := ch.Delta
				if reasoning := d.Reasoning + d.ReasoningContent; reasoning != "" {
					onDelta(Delta{Reasoning: reasoning})
				}
				if d.Content != "" {
					content.WriteString(d.Content)
					onDelta(Delta{Content: d.Content})
				}
				for _, f := range d.ToolCalls {
					calls.add(f)
				}
			}
		}
		if err != nil {
			break
		}
	}
	if !finished {
		return Turn{}, streamError("the model stream ended early")
	}
	return Turn{Content: content.String(), ToolCalls: calls.calls()}, nil
}

// assembler joins tool call fragments. A call's id and name come in its first
// fragment and the arguments may be split across many.
type assembler struct {
	list    []*ToolCall
	byIndex map[int]*ToolCall
}

func (a *assembler) add(f toolFragment) {
	call := a.byIndex[f.Index]
	// Some backends give every call of a turn index 0; a new id still marks a
	// new call.
	if call == nil || (f.ID != "" && call.ID != "" && f.ID != call.ID) {
		call = &ToolCall{Type: "function"}
		if a.byIndex == nil {
			a.byIndex = map[int]*ToolCall{}
		}
		a.byIndex[f.Index] = call
		a.list = append(a.list, call)
	}
	if f.ID != "" {
		call.ID = f.ID
	}
	// The name may be split too, or repeated in full by some backends.
	if f.Function.Name != call.Function.Name {
		call.Function.Name += f.Function.Name
	}
	call.Function.Arguments += f.Function.Arguments
}

func (a *assembler) calls() []ToolCall {
	var out []ToolCall
	for i, c := range a.list {
		if c.ID == "" {
			c.ID = fmt.Sprintf("call_%d", i+1)
		}
		out = append(out, *c)
	}
	return out
}
