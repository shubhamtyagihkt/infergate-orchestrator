package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"

	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/agent"
	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/gateway"
)

const maxRequestBody = 8 << 20

// chat serves POST /v1/agent/chat.
func (s *server) chat(w http.ResponseWriter, r *http.Request) {
	req, err := parseRequest(http.MaxBytesReader(w, r.Body, maxRequestBody))
	if err != nil {
		writeError(w, http.StatusBadRequest, errorCode(err), err.Error())
		return
	}

	stream := &eventStream{w: w}
	err = s.agent.Run(r.Context(), req, stream.send)
	if r.Context().Err() != nil {
		return // the client is gone
	}
	if err != nil {
		var ge *gateway.Error
		if !errors.As(err, &ge) {
			if !errors.Is(err, context.Canceled) {
				log.Printf("agent: %v", err)
			}
			ge = &gateway.Error{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal error"}
		}
		// Until the first event the status line is unsent and can carry the
		// failure.
		if !stream.started {
			writeError(w, ge.Status, ge.Code, ge.Message)
			return
		}
		stream.send(agent.NewFailure(ge.Code, ge.Message))
	}
	stream.send(agent.NewDone())
	stream.write("[DONE]")
}

// requestError is a fault in the client's request.
type requestError struct{ code, message string }

func (e *requestError) Error() string { return e.message }

func errorCode(err error) string {
	var re *requestError
	if errors.As(err, &re) {
		return re.code
	}
	return "invalid_request"
}

func parseRequest(body io.Reader) (*agent.Request, error) {
	var in struct {
		agent.Request
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(body).Decode(&in); err != nil {
		return nil, &requestError{"invalid_json", "request body is not a valid request: " + err.Error()}
	}
	req := &in.Request
	if req.Model == "" {
		return nil, &requestError{"missing_model", "the 'model' field is required"}
	}
	if len(in.Messages) == 0 {
		return nil, &requestError{"missing_messages", "the 'messages' field is required"}
	}
	for i, m := range in.Messages {
		switch m.Role {
		case "user", "assistant", "system":
		default:
			return nil, &requestError{"invalid_request", fmt.Sprintf("messages[%d].role must be user, assistant or system", i)}
		}
		req.Messages = append(req.Messages, gateway.Message{Role: m.Role, Content: m.Content})
	}
	if l := req.Location; l != nil && (l.Lat < -90 || l.Lat > 90 || l.Lon < -180 || l.Lon > 180) {
		return nil, &requestError{"invalid_request", "'location' is out of range"}
	}
	if size := req.Image.Size; size != "" && !imageSize.MatchString(size) {
		return nil, &requestError{"invalid_request", "'image.size' must look like 512x512"}
	}
	if seed := req.Image.Seed; seed != nil && *seed < 0 {
		return nil, &requestError{"invalid_request", "'image.seed' must be 0 or more"}
	}
	return req, nil
}

var imageSize = regexp.MustCompile(`^[1-9][0-9]{1,3}x[1-9][0-9]{1,3}$`)

// eventStream writes Server-Sent Events. The headers go out with the first one.
type eventStream struct {
	w       http.ResponseWriter
	started bool
}

func (s *eventStream) send(event any) {
	b, err := json.Marshal(event)
	if err != nil {
		log.Printf("encoding event: %v", err)
		return
	}
	s.write(string(b))
}

// write sends one data line. Errors are ignored: a client that has gone is
// noticed through the request context, which also stops the work.
func (s *eventStream) write(data string) {
	if !s.started {
		s.started = true
		h := s.w.Header()
		h.Set("Content-Type", "text/event-stream")
		h.Set("Cache-Control", "no-cache")
		h.Set("X-Accel-Buffering", "no")
		s.w.WriteHeader(http.StatusOK)
	}
	_, _ = fmt.Fprintf(s.w, "data: %s\n\n", data)
	_ = http.NewResponseController(s.w).Flush()
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"message": message, "code": code}})
}
