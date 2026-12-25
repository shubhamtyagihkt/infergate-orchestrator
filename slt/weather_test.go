package slt_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"go.versusclub.in/arena"

	"github.com/shubhamtyagihkt/infergate-orchestrator/slt/harness"
)

const weatherQuestion = "What is the weather where I am right now? Use the get_weather tool."

func weatherBody() map[string]any {
	b := body(ollama.Model(), weatherQuestion)
	b["location"] = map[string]float64{"lat": 51.5074, "lon": -0.1278}
	return b
}

// noKeyIn fails if the key reached the client or the logs.
func noKeyIn(r *harness.StreamResult, key string) error {
	if strings.Contains(r.Raw, key) || strings.Contains(orchestrator.Logs(), key) {
		return fmt.Errorf("the API key leaked")
	}
	return nil
}

func TestWeather(t *testing.T) {
	key := os.Getenv("OPENWEATHER_API_KEY")
	if key == "" {
		t.Skip("OPENWEATHER_API_KEY is not set: skipping the test against the real OpenWeather")
	}
	arena.Run(t, []arena.TestCase{{
		Name:   "the model reads the weather at the user's location",
		Stubs:  stack(key, noImages),
		Action: send(weatherBody()),
		Assertions: []arena.Assertion{harness.AssertStream(func(r *harness.StreamResult) error {
			if err := harness.Completed(r); err != nil {
				return err
			}
			if s := r.Statuses("get_weather"); !strings.HasPrefix(s, "running,done") {
				return fmt.Errorf("get_weather statuses %q: %+v", s, r.Of("tool_status"))
			}
			return noKeyIn(r, key)
		})},
		Cleaners: cleaners(),
	}})
}

// TestWeatherRejectedKey needs no real key: OpenWeather refuses this one, the
// model is told so and still answers.
func TestWeatherRejectedKey(t *testing.T) {
	const badKey = "0000000000000000000000000000dead"
	arena.Run(t, []arena.TestCase{{
		Name:   "a tool failure reaches the client and the model",
		Stubs:  stack(badKey, noImages),
		Action: send(weatherBody()),
		Assertions: []arena.Assertion{harness.AssertStream(func(r *harness.StreamResult) error {
			if err := harness.Completed(r); err != nil {
				return err
			}
			if s := r.Statuses("get_weather"); !strings.HasPrefix(s, "running,error") {
				return fmt.Errorf("get_weather statuses %q: %+v", s, r.Of("tool_status"))
			}
			for _, e := range r.Of("tool_status") {
				if e.Status == "error" && !strings.Contains(e.Message, "rejected the API key") {
					return fmt.Errorf("message %q", e.Message)
				}
			}
			return noKeyIn(r, badKey)
		})},
		Cleaners: cleaners(),
	}})
}

func TestWeatherWithoutKey(t *testing.T) {
	arena.Run(t, []arena.TestCase{{
		Name:   "get_weather is not offered",
		Stubs:  stack("", noImages),
		Action: send(weatherBody()),
		Assertions: []arena.Assertion{harness.AssertStream(func(r *harness.StreamResult) error {
			if r.Status != 200 || !r.Done {
				return fmt.Errorf("status %d, done %v", r.Status, r.Done)
			}
			// The model may still ask for it by name, which is refused.
			if s := r.Statuses("get_weather"); strings.Contains(s, "running") {
				return fmt.Errorf("get_weather ran: %q", s)
			}
			if !strings.Contains(orchestrator.Logs(), "get_weather is not offered") {
				return fmt.Errorf("no startup warning in the logs")
			}
			return nil
		})},
		Cleaners: cleaners(),
	}})
}
