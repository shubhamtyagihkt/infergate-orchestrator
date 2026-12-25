package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func sse(events ...string) string {
	var b strings.Builder
	for _, e := range events {
		b.WriteString("data: " + e + "\n\n")
	}
	return b.String()
}

func call(id, name, args string) ToolCall {
	return ToolCall{ID: id, Type: "function", Function: FunctionCall{Name: name, Arguments: args}}
}

func TestReadStream(t *testing.T) {
	tests := []struct {
		name    string
		stream  string
		want    Turn
		deltas  []Delta
		wantErr string
	}{
		{
			name: "text and reasoning",
			stream: sse(`{"choices":[{"delta":{"reasoning":"a"}}]}`,
				`{"choices":[{"delta":{"reasoning_content":"b"}}]}`,
				`{"choices":[{"delta":{"content":"Hel"}}]}`,
				`{"choices":[{"delta":{"content":"lo"},"finish_reason":"stop"}]}`,
				`{"choices":[],"usage":{}}`, `[DONE]`),
			want:   Turn{Content: "Hello"},
			deltas: []Delta{{Reasoning: "a"}, {Reasoning: "b"}, {Content: "Hel"}, {Content: "lo"}},
		},
		{
			name: "fragmented tool calls",
			stream: sse(
				`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"x","function":{"name":"get_","arguments":""}}]}}]}`,
				`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"weather","arguments":"{\"ci"}}]}}]}`,
				`{"choices":[{"delta":{"tool_calls":[{"index":1,"id":"y","function":{"name":"b","arguments":"{}"}}]}}]}`,
				`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"ty\":\"Pune\"}"}}]}}]}`,
				`{"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`, `[DONE]`),
			want: Turn{ToolCalls: []ToolCall{call("x", "get_weather", `{"city":"Pune"}`), call("y", "b", "{}")}},
		},
		{
			name: "two calls sharing an index, and a repeated name",
			stream: sse(
				`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"x","function":{"name":"a","arguments":"{"}}]}}]}`,
				`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"x","function":{"name":"a","arguments":"}"}}]}}]}`,
				`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"y","function":{"name":"b","arguments":"{}"}}]}}]}`,
				`[DONE]`),
			want: Turn{ToolCalls: []ToolCall{call("x", "a", "{}"), call("y", "b", "{}")}},
		},
		{
			name:   "missing id",
			stream: sse(`{"choices":[{"delta":{"tool_calls":[{"function":{"name":"a","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`),
			want:   Turn{ToolCalls: []ToolCall{call("call_1", "a", "{}")}},
		},
		{name: "in-band error", stream: sse(`{"error":{"message":"boom"}}`), wantErr: "boom"},
		{name: "cut off", stream: sse(`{"choices":[{"delta":{"content":"a"}}]}`), wantErr: "ended early", deltas: []Delta{{Content: "a"}}},
		{name: "garbage", stream: sse(`{`), wantErr: "unreadable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var deltas []Delta
			got, err := readStream(strings.NewReader(tt.stream), func(d Delta) { deltas = append(deltas, d) })
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("turn = %+v, want %+v", got, tt.want)
			}
			if !reflect.DeepEqual(deltas, tt.deltas) {
				t.Errorf("deltas = %+v, want %+v", deltas, tt.deltas)
			}
		})
	}
}

func TestChatSendsRequest(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = io.WriteString(w, sse(`[DONE]`))
	}))
	defer srv.Close()

	temp := 0.0
	_, err := New(srv.URL).Chat(context.Background(), ChatRequest{Model: "m", Temperature: &temp, ReasoningEffort: "none"}, func(Delta) {})
	if err != nil {
		t.Fatal(err)
	}
	if got["model"] != "m" || got["stream"] != true || got["temperature"] != 0.0 || got["reasoning_effort"] != "none" {
		t.Errorf("request = %v", got)
	}
}

func TestChatErrors(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		code, msg  string
		wantStatus int
	}{
		{"openai error", 404, `{"error":{"message":"no model","code":"model_not_found"}}`, "model_not_found", "no model", 404},
		{"string error", 400, `{"error":"does not support tools"}`, "gateway_error", "does not support tools", 400},
		{"numeric code", 500, `{"error":{"message":"m","code":500}}`, "gateway_error", "m", 500},
		{"not json", 503, `oops`, "gateway_error", "the model gateway answered 503", 503},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer srv.Close()
			_, err := New(srv.URL).Chat(context.Background(), ChatRequest{}, func(Delta) {})
			var e *Error
			if !errors.As(err, &e) || e.Code != tt.code || e.Message != tt.msg || e.Status != tt.wantStatus {
				t.Errorf("err = %#v", err)
			}
		})
	}
}

func TestChatUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	_, err := New(srv.URL).Chat(context.Background(), ChatRequest{}, func(Delta) {})
	var e *Error
	if !errors.As(err, &e) || e.Code != "gateway_unavailable" || strings.Contains(e.Message, "127.0.0.1") {
		t.Errorf("err = %v", err)
	}
}
