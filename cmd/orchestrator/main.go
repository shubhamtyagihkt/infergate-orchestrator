// Command orchestrator runs the LLM tool loop in front of an OpenAI-compatible
// gateway.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/agent"
	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/config"
	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/gateway"
	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/server"
	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/tools"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Parse(os.Args[1:], os.Getenv, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		log.Fatal(err)
	}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		log.Fatal(err)
	}
	gw := gateway.New(cfg.GatewayURL)
	if cfg.OpenWeatherKey == "" {
		log.Print("OPENWEATHER_API_KEY is not set: get_weather is not offered")
	}
	a := &agent.Agent{Chat: gw, Tools: tools.All(tools.Env{Config: cfg, Gateway: gw}), MaxSteps: cfg.MaxSteps}
	log.Printf("listening on %s, gateway %s", ln.Addr(), cfg.GatewayURL)
	if err := serve(ctx, ln, server.New(a)); err != nil {
		log.Fatal(err)
	}
}

// shutdownGrace is how long running requests get to finish on shutdown.
const shutdownGrace = 10 * time.Second

// serve serves h on ln until ctx ends. Requests still running after the grace
// period are cut off, which cancels their work.
func serve(ctx context.Context, ln net.Listener, h http.Handler) error {
	// No WriteTimeout: replies are streamed for as long as generation takes.
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil {
		return srv.Close()
	}
	return nil
}
