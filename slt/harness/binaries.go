package harness

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.versusclub.in/arena"
)

// ImageModel is the image model name in the gateway's config.
const ImageModel = "z-image-turbo"

// GatewayConfig says where the gateway's backends are.
type GatewayConfig struct {
	ChatModel string
	ChatURL   string // an Ollama server
	ImageURL  string // an sd-server
}

// Gateway is the real infergate-lite binary.
type Gateway struct{ Service }

// Launch starts an instance on a free port.
func (g *Gateway) Launch(cfg GatewayConfig) arena.Stub {
	return arena.StubFunc(func() error {
		addr, err := FreeAddr()
		if err != nil {
			return err
		}
		yaml := fmt.Sprintf(`listen: %q
log_db: %q
backends:
  ollama: {kind: ollama, base_url: %q}
  sdcpp: {kind: sdcpp, base_url: %q, timeout: 10m}
models:
  %q: {backend: ollama}
  %q: {backend: sdcpp}
`, addr, filepath.Join(g.tmp, "requests.db"), cfg.ChatURL, cfg.ImageURL, cfg.ChatModel, ImageModel)
		path := filepath.Join(g.tmp, "config.yaml")
		if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
			return err
		}
		return g.launch(addr, nil, "-config", path)
	})
}

// Orchestrator is the real orchestrator binary.
type Orchestrator struct{ Service }

// Launch starts an instance on a free port, using the gateway that gatewayURL
// returns at launch time. weatherKey "" means no OpenWeather key.
func (o *Orchestrator) Launch(gatewayURL func() string, weatherKey string) arena.Stub {
	return arena.StubFunc(func() error {
		addr, err := FreeAddr()
		if err != nil {
			return err
		}
		var env []string
		if weatherKey != "" {
			env = append(env, "OPENWEATHER_API_KEY="+weatherKey)
		}
		return o.launch(addr, env, "-listen", addr, "-gateway", strings.TrimRight(gatewayURL(), "/"))
	})
}
