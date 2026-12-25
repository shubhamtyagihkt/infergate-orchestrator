package slt_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"go.versusclub.in/arena"
	"go.versusclub.in/arena/pkg/arenahttp"

	"github.com/shubhamtyagihkt/infergate-orchestrator/slt/harness"
)

const chatPath = "/v1/agent/chat"

// stack launches a gateway and an orchestrator in front of it.
func stack(weatherKey, imageURL string) []arena.Stub {
	return []arena.Stub{
		gateway.Launch(harness.GatewayConfig{ChatModel: ollama.Model(), ChatURL: ollama.URL(), ImageURL: imageURL}),
		orchestrator.Launch(gateway.URL, weatherKey),
	}
}

func cleaners() []arena.Cleaner {
	return []arena.Cleaner{orchestrator.Cleaner(), gateway.Cleaner()}
}

func body(model, content string) map[string]any {
	return map[string]any{
		"model":       model,
		"temperature": 0,
		"messages":    []map[string]string{{"role": "user", "content": content}},
	}
}

func send(b any) func() any {
	return func() any { return orchestrator.Chat(context.Background(), b, nil) }
}

func TestHealth(t *testing.T) {
	arena.Run(t, []arena.TestCase{{
		Name:   "healthz answers",
		Stubs:  stack("", noImages),
		Action: func() any { return orchestrator.Client().Get("/healthz") },
		Assertions: []arena.Assertion{
			arenahttp.AssertStatus(200),
			arenahttp.AssertJSON("status", "ok"),
		},
		Cleaners: cleaners(),
	}})
}

func TestChat(t *testing.T) {
	arena.Run(t, []arena.TestCase{{
		Name:       "a reply streams through both services",
		Stubs:      stack("", noImages),
		Action:     send(body(ollama.Model(), "Say hello.")),
		Assertions: []arena.Assertion{harness.AssertStream(harness.Completed)},
		Cleaners:   cleaners(),
	}})
}

func TestChatErrors(t *testing.T) {
	errCase := func(name string, stubs []arena.Stub, b any, status int, code string) arena.TestCase {
		return arena.TestCase{
			Name:   name,
			Stubs:  stubs,
			Action: func() any { return orchestrator.Client().Post(chatPath, b) },
			Assertions: []arena.Assertion{
				arenahttp.AssertStatus(status),
				arenahttp.AssertHeader("Content-Type", "application/json"),
				arenahttp.AssertJSON("error.code", code),
				arenahttp.AssertJSONExists("error.message"),
			},
			Cleaners: cleaners(),
		}
	}
	noGateway := []arena.Stub{orchestrator.Launch(func() string { return noImages }, "")}

	arena.Run(t, []arena.TestCase{
		errCase("unknown model is the gateway's 404", stack("", noImages), body("no-such-model", "hi"), 404, "model_not_found"),
		errCase("gateway down is 502", noGateway, body(ollama.Model(), "hi"), 502, "gateway_unavailable"),
		errCase("missing model is 400", stack("", noImages), map[string]any{}, 400, "missing_model"),
	})
}

// TestClientCancel: closing the connection to the orchestrator must stop the
// generation all the way down to the model server.
func TestClientCancel(t *testing.T) {
	relay := &harness.Relay{Target: ollama.URL}
	if err := relay.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = relay.Stop(context.Background()) })

	arena.Run(t, []arena.TestCase{{
		Name: "disconnecting mid-reply closes the model server connection",
		Stubs: []arena.Stub{
			relay.Reset(),
			gateway.Launch(harness.GatewayConfig{ChatModel: ollama.Model(), ChatURL: relay.URL(), ImageURL: noImages}),
			orchestrator.Launch(gateway.URL, ""),
		},
		Action: func() any {
			return orchestrator.Chat(context.Background(), body(ollama.Model(), "Write a very long story about a lighthouse."),
				func(n int) bool { return n == 3 })
		},
		Assertions: []arena.Assertion{
			harness.AssertStream(func(r *harness.StreamResult) error {
				if r.Status != 200 || len(r.Events) != 3 {
					return fmt.Errorf("status %d with %d events, want 200 with 3", r.Status, len(r.Events))
				}
				return nil
			}),
			arena.TryEvery(5*time.Second, 100*time.Millisecond, 3, relay.AssertBackendIdle(300*time.Millisecond)),
			arena.AssertionFunc(func() error {
				if relay.BackendBytes() == 0 {
					return errors.New("the model server was never reached through the relay")
				}
				return nil
			}),
		},
		Cleaners: cleaners(),
	}})
}
