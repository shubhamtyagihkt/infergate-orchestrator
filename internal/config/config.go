// Package config reads the orchestrator's settings from flags and the
// environment. A flag wins over its environment variable.
package config

import (
	"flag"
	"fmt"
	"io"
	"net/url"
	"strings"
)

// Config is the orchestrator's configuration.
type Config struct {
	Listen     string
	GatewayURL string
}

// Parse reads args (without the program name) and the environment. Usage and
// flag errors are written to output.
func Parse(args []string, getenv func(string) string, output io.Writer) (Config, error) {
	env := func(key, def string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return def
	}
	var c Config
	fs := flag.NewFlagSet("orchestrator", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.StringVar(&c.Listen, "listen", env("ORCHESTRATOR_LISTEN", "127.0.0.1:8090"), "listen address (env ORCHESTRATOR_LISTEN)")
	fs.StringVar(&c.GatewayURL, "gateway", env("GATEWAY_URL", "http://localhost:8080"), "OpenAI-compatible gateway base URL (env GATEWAY_URL)")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	var err error
	if c.GatewayURL, err = baseURL("gateway", c.GatewayURL); err != nil {
		return Config{}, err
	}
	return c, nil
}

func baseURL(name, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("%s URL must be an http or https URL with a host", name)
	}
	return strings.TrimRight(raw, "/"), nil
}
