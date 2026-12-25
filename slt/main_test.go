// Package slt_test runs the service level tests: the real orchestrator and
// infergate-lite binaries against a real Ollama, and against the real
// OpenWeather and sd-server when they are configured. Nothing is faked.
//
//	SLT_GATEWAY_DIR      infergate-lite checkout (default ../../infergate-lite)
//	SLT_OLLAMA_URL       default http://localhost:11434
//	SLT_OLLAMA_MODEL     default qwen2.5:0.5b
//	OPENWEATHER_API_KEY  enables the weather test that needs a real key
//	SLT_SD_URL           a running sd-server, enables image generation
package slt_test

import (
	"context"
	"log"
	"os"
	"testing"
	"time"

	"go.versusclub.in/arena"

	"github.com/shubhamtyagihkt/infergate-orchestrator/slt/harness"
)

var (
	ollama       = &harness.Ollama{}
	gateway      = &harness.Gateway{Service: harness.Service{Package: "./cmd/infergate"}}
	orchestrator = &harness.Orchestrator{Service: harness.Service{Module: "..", Package: "./cmd/orchestrator"}}
	// noImages is where the gateway looks for sd-server when a test needs none.
	noImages string
)

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	gateway.Module = os.Getenv("SLT_GATEWAY_DIR")
	if gateway.Module == "" {
		gateway.Module = "../../infergate-lite"
	}
	addr, err := harness.FreeAddr()
	if err != nil {
		log.Print(err)
		return 1
	}
	noImages = "http://" + addr

	lcs := []arena.LifeCycle{ollama, gateway, orchestrator}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	defer func() {
		if err := arena.StopAll(context.Background(), lcs...); err != nil {
			log.Print(err)
		}
	}()
	if err := arena.StartAll(ctx, lcs...); err != nil {
		log.Print(err)
		return 1
	}
	return m.Run()
}
