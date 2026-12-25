package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/agent"
	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/gateway"
)

// newServer serves the orchestrator against a fake gateway.
func newServer(t *testing.T, gw http.HandlerFunc) *httptest.Server {
	t.Helper()
	g := httptest.NewServer(gw)
	t.Cleanup(g.Close)
	s := httptest.NewServer(New(&agent.Agent{Chat: gateway.New(g.URL), MaxSteps: 3}))
	t.Cleanup(s.Close)
	return s
}

func post(t *testing.T, url, body string) (*http.Response, string) {
	t.Helper()
	resp, err := http.Post(url+"/v1/agent/chat", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(b)
}

const hello = `{"model":"m","messages":[{"role":"user","content":"hi"}]}`

func TestChatStream(t *testing.T) {
	s := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"yo\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	})
	resp, body := post(t, s.URL, hello)
	want := "data: {\"type\":\"delta\",\"content\":\"yo\"}\n\ndata: {\"type\":\"done\"}\n\ndata: [DONE]\n\n"
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" || body != want {
		t.Errorf("status %d, body %q", resp.StatusCode, body)
	}
}

func TestChatFailureMidStream(t *testing.T) {
	s := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"yo\"}}]}\n\n")
	})
	resp, body := post(t, s.URL, hello)
	if resp.StatusCode != 200 || !strings.Contains(body, `"type":"error","code":"backend_stream_error"`) || !strings.HasSuffix(body, "data: [DONE]\n\n") {
		t.Errorf("status %d, body %q", resp.StatusCode, body)
	}
}

func TestChatErrorsBeforeStream(t *testing.T) {
	s := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":{"message":"no such model","code":"model_not_found"}}`)
	})
	tests := []struct {
		name, body string
		status     int
		code       string
	}{
		{"gateway error", hello, 404, "model_not_found"},
		{"bad json", `{`, 400, "invalid_json"},
		{"no model", `{"messages":[{"role":"user","content":"x"}]}`, 400, "missing_model"},
		{"no messages", `{"model":"m"}`, 400, "missing_messages"},
		{"bad role", `{"model":"m","messages":[{"role":"tool","content":"x"}]}`, 400, "invalid_request"},
		{"bad image size", `{"model":"m","messages":[{"role":"user","content":"x"}],"image":{"size":"big"}}`, 400, "invalid_request"},
		{"bad seed", `{"model":"m","messages":[{"role":"user","content":"x"}],"image":{"seed":-1}}`, 400, "invalid_request"},
		{"bad location", `{"model":"m","messages":[{"role":"user","content":"x"}],"location":{"lat":91,"lon":0}}`, 400, "invalid_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, body := post(t, s.URL, tt.body)
			if resp.StatusCode != tt.status || resp.Header.Get("Content-Type") != "application/json" || !strings.Contains(body, `"code":"`+tt.code+`"`) {
				t.Errorf("status %d, body %s", resp.StatusCode, body)
			}
		})
	}
}

func TestChatDisconnectCancelsGateway(t *testing.T) {
	cancelled := make(chan struct{})
	s := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"yo\"}}]}\n\n")
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
		close(cancelled)
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, s.URL+"/v1/agent/chat", strings.NewReader(hello))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if _, err := resp.Body.Read(make([]byte, 64)); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("the gateway request was not cancelled")
	}
}
