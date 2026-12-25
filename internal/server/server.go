// Package server is the orchestrator's HTTP surface.
package server

import (
	"encoding/json"
	"net/http"
)

// New returns the handler serving the orchestrator's endpoints.
func New() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", health)
	return mux
}

// health reports that the process is serving. It does not call the gateway.
func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}
