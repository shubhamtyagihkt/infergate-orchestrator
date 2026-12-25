// Package server is the orchestrator's HTTP surface.
package server

import (
	"encoding/json"
	"net/http"

	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/agent"
)

type server struct{ agent *agent.Agent }

// New returns the handler serving the orchestrator's endpoints.
func New(a *agent.Agent) http.Handler {
	s := &server{agent: a}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/agent/chat", s.chat)
	mux.HandleFunc("GET /healthz", health)
	return mux
}

// health reports that the process is serving. It does not call the gateway.
func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}
