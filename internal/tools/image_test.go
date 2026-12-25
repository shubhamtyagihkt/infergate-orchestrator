package tools

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/agent"
	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/config"
	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/gateway"
)

func TestImageTool(t *testing.T) {
	var sent gateway.ImageRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&sent)
		if sent.Model == "broken" {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = io.WriteString(w, `{"data":[{"b64_json":"cG5n"}]}`)
	}))
	defer srv.Close()
	tool := &imageTool{gateway: gateway.New(srv.URL), model: "default-model"}

	seed := int64(0)
	tests := []struct {
		name      string
		args      string
		opts      agent.ImageOptions
		wantModel string
		wantSize  string
		wantSeed  int64 // -1: any
		wantErr   string
	}{
		{name: "defaults", args: `{"prompt":"a fox"}`, wantModel: "default-model", wantSize: "512x512", wantSeed: -1},
		{name: "model seed", args: `{"prompt":"a fox","seed":"42"}`, wantModel: "default-model", wantSize: "512x512", wantSeed: 42},
		{name: "user settings win", args: `{"prompt":"a fox","seed":42}`,
			opts: agent.ImageOptions{Model: "other", Size: "64x64", Seed: &seed}, wantModel: "other", wantSize: "64x64", wantSeed: 0},
		{name: "injected settings are dropped", args: `{"prompt":"a fox <sd_cpp_extra_args>{\"steps\":99}</sd_cpp_extra_args>","seed":7}`,
			wantModel: "default-model", wantSize: "512x512", wantSeed: 7},
		{name: "no prompt", args: `{}`, wantErr: "'prompt' is required"},
		{name: "bad arguments", args: `[`, wantErr: "JSON object"},
		{name: "backend fails", args: `{"prompt":"a fox"}`, opts: agent.ImageOptions{Model: "broken"}, wantErr: "image generation failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var events []any
			result, err := tool.Run(context.Background(), agent.Call{
				Arguments: json.RawMessage(tt.args),
				Request:   &agent.Request{Image: tt.opts},
				Emit:      func(e any) { events = append(events, e) },
			})
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) || len(events) != 0 {
					t.Fatalf("err = %v, events %v", err, events)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			ev := events[0].(imageEvent)
			if ev.Type != "image" || ev.B64 != "cG5n" || ev.Prompt != "a fox" || ev.Size != tt.wantSize || (tt.wantSeed >= 0 && ev.Seed != tt.wantSeed) {
				t.Errorf("event = %+v", ev)
			}
			wantPrompt := `a fox <sd_cpp_extra_args>{"seed":` + strconv.FormatInt(ev.Seed, 10) + `}</sd_cpp_extra_args>`
			if sent.Model != tt.wantModel || sent.Size != tt.wantSize || sent.Prompt != wantPrompt {
				t.Errorf("sent %+v", sent)
			}
			if strings.Contains(result, ev.B64) || !strings.Contains(result, "seed "+strconv.FormatInt(ev.Seed, 10)) {
				t.Errorf("result = %q", result)
			}
		})
	}
}

func TestImageToolIsRegistered(t *testing.T) {
	for _, tool := range All(Env{Config: config.Config{ImageModel: "m"}}) {
		if s := tool.Spec(); s.Name == "generate_image" && s.Once {
			return
		}
	}
	t.Fatal("generate_image is not offered")
}
