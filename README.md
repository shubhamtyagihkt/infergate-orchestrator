# infergate-orchestrator

A small, stateless Go service that runs the LLM tool loop for infergate chat,
in front of the [infergate-lite](https://github.com/shubhamtyagihkt/infergate-lite)
gateway. The API is in [docs/api.md](docs/api.md); `GET /healthz` is the health
check.

## Run

```sh
make build
OPENWEATHER_API_KEY=... bin/orchestrator
```

| Flag | Environment | Default |
| --- | --- | --- |
| `-listen` | `ORCHESTRATOR_LISTEN` | `127.0.0.1:8090` |
| `-gateway` | `GATEWAY_URL` | `http://localhost:8080` |
| `-image-model` | `IMAGE_MODEL` | `z-image-turbo` |
| `-openweather-url` | `OPENWEATHER_URL` | `https://api.openweathermap.org` |
| `-max-steps` | | `5` model turns per request |
| | `OPENWEATHER_API_KEY` | unset: `get_weather` is not offered |

There is no authentication: keep it on loopback or behind the BFF.

## Tools

| Tool | |
| --- | --- |
| `generate_image` | draws through the gateway; one image per request |
| `get_weather` | OpenWeather current weather, at the request's `location` or a named city |

To add a tool, add one file to `internal/tools`: implement `agent.Tool` and
call `register` from `init`. Gateway changes are not needed, as it passes tool
calls through.

## Development

```sh
make check    # gofmt, vet, build, unit tests (-race)
make slt      # service level tests
```

### Service level tests

`slt/` is a separate module (it uses the private `go.versusclub.in/arena`). It
builds the real gateway and orchestrator and runs them against a real Ollama.

```sh
export GOPRIVATE=go.versusclub.in   # and git access to the arena repo
ollama pull qwen2.5:0.5b            # Ollama must be running
make slt
```

| Variable | Default | |
| --- | --- | --- |
| `SLT_GATEWAY_DIR` | `../infergate-lite` | gateway checkout, with image support |
| `SLT_OLLAMA_URL` | `http://localhost:11434` | |
| `SLT_OLLAMA_MODEL` | `qwen2.5:0.5b` | must support tools |
| `OPENWEATHER_API_KEY` | | unset: the real weather test is skipped |
| `SLT_SD_URL` | | a running sd-server; unset: image generation is skipped |

CI needs the repository secrets `ARENA_READ_TOKEN` and `OPENWEATHER_API_KEY`.
It builds the gateway from its `main` branch, or from the `GATEWAY_REF`
repository variable.
