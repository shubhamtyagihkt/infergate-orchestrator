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
	ImageModel string
	MaxSteps   int
	// OpenWeatherURL is the OpenWeather API base URL.
	OpenWeatherURL string
	// OpenWeatherKey comes from the environment only: a flag would show in
	// the process list. It is secret, so do not print Config.
	OpenWeatherKey string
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
	fs.StringVar(&c.ImageModel, "image-model", env("IMAGE_MODEL", "z-image-turbo"), "image model used when a request names none (env IMAGE_MODEL)")
	fs.StringVar(&c.OpenWeatherURL, "openweather-url", env("OPENWEATHER_URL", "https://api.openweathermap.org"), "OpenWeather API base URL (env OPENWEATHER_URL); the key is read from OPENWEATHER_API_KEY")
	fs.IntVar(&c.MaxSteps, "max-steps", 5, "most model turns per request")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	var err error
	if c.GatewayURL, err = baseURL("gateway", c.GatewayURL); err != nil {
		return Config{}, err
	}
	if c.OpenWeatherURL, err = baseURL("OpenWeather", c.OpenWeatherURL); err != nil {
		return Config{}, err
	}
	c.OpenWeatherKey = strings.TrimSpace(getenv("OPENWEATHER_API_KEY"))
	if c.MaxSteps < 2 {
		return Config{}, fmt.Errorf("max-steps must be at least 2 for tools to be usable")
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
