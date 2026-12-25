package harness

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"go.versusclub.in/arena"
)

// Event is one event of the agent stream.
type Event struct {
	Type    string `json:"type"`
	Content string `json:"content"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Message string `json:"message"`
	Code    string `json:"code"`
	B64     string `json:"b64"`
	Prompt  string `json:"prompt"`
	Seed    *int64 `json:"seed"`
	Size    string `json:"size"`
}

// StreamResult is the outcome of one request to /v1/agent/chat.
type StreamResult struct {
	Status int
	Events []Event
	// Done says the stream ended with "data: [DONE]".
	Done bool
	// Raw is the response body as received.
	Raw string
	Err error
}

// Of returns the events of one type.
func (r *StreamResult) Of(typ string) []Event {
	var out []Event
	for _, e := range r.Events {
		if e.Type == typ {
			out = append(out, e)
		}
	}
	return out
}

// Statuses returns the statuses reported for a tool, in order.
func (r *StreamResult) Statuses(tool string) string {
	var s []string
	for _, e := range r.Of("tool_status") {
		if e.Name == tool {
			s = append(s, e.Status)
		}
	}
	return strings.Join(s, ",")
}

// Chat sends body to the agent endpoint and reads the whole stream. onEvent,
// if not nil, is called per event; returning true disconnects, as a client
// that gives up does.
func (o *Orchestrator) Chat(ctx context.Context, body any, onEvent func(n int) (stop bool)) *StreamResult {
	res := &StreamResult{}
	b, err := json.Marshal(body)
	if err != nil {
		res.Err = err
		return res
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.URL()+"/v1/agent/chat", strings.NewReader(string(b)))
	if err != nil {
		res.Err = err
		return res
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		res.Err = err
		return res
	}
	defer resp.Body.Close()
	res.Status = resp.StatusCode

	var raw strings.Builder
	defer func() { res.Raw = raw.String() }()
	sc := bufio.NewScanner(io.TeeReader(resp.Body, &raw))
	sc.Buffer(make([]byte, 0, 64<<10), 32<<20) // an image is one long line
	for sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			res.Done = true
			continue
		}
		var e Event
		if err := json.Unmarshal([]byte(data), &e); err != nil {
			res.Err = fmt.Errorf("bad event: %w", err)
			return res
		}
		res.Events = append(res.Events, e)
		if onEvent != nil && onEvent(len(res.Events)) {
			return res
		}
	}
	res.Err = sc.Err()
	return res
}

// AssertStream builds an assertion over a StreamResult action output.
func AssertStream(fn func(r *StreamResult) error) arena.OutputAssertion {
	return arena.OutputFunc(func(output any) error {
		r, ok := output.(*StreamResult)
		if !ok {
			return fmt.Errorf("action output is %T, want *harness.StreamResult", output)
		}
		if r.Err != nil {
			return fmt.Errorf("stream failed: %w", r.Err)
		}
		return fn(r)
	})
}

// Completed checks a stream that answered without failing.
func Completed(r *StreamResult) error {
	switch {
	case r.Status != http.StatusOK:
		return fmt.Errorf("status %d: %s", r.Status, r.Raw)
	case !r.Done:
		return fmt.Errorf("stream did not end with [DONE]")
	case len(r.Events) == 0 || r.Events[len(r.Events)-1].Type != "done":
		return fmt.Errorf("last event is not done")
	case len(r.Of("error")) > 0:
		return fmt.Errorf("error event: %+v", r.Of("error"))
	case len(r.Of("delta")) == 0:
		return fmt.Errorf("no reply text")
	}
	return nil
}
