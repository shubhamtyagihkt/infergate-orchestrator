package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/agent"
	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/gateway"
)

const weatherTimeout = 10 * time.Second

var errUnknownPlace = errors.New("the weather service does not know that place")

func init() {
	register(func(env Env) agent.Tool {
		// Without a key the tool is not offered.
		if env.Config.OpenWeatherKey == "" {
			return nil
		}
		return newWeatherTool(env.Config.OpenWeatherURL, env.Config.OpenWeatherKey)
	})
}

// weatherTool is get_weather, backed by OpenWeather's current weather API.
//
// The API takes the key in the query string, so request URLs, and the errors
// of net/http that quote them, must never be logged or returned.
type weatherTool struct {
	baseURL string
	key     string
	http    *http.Client
}

func newWeatherTool(baseURL, key string) *weatherTool {
	return &weatherTool{baseURL: baseURL, key: key, http: &http.Client{
		Timeout: weatherTimeout,
		// A redirect could carry the key to another host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (t *weatherTool) Spec() agent.Spec {
	return agent.Spec{Function: gateway.Function{
		Name:        "get_weather",
		Description: "Get the current weather, either where the user is or in a named city.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"city": map[string]any{
					"type":        "string",
					"description": "City name. Leave it out for the weather where the user is.",
				},
			},
		},
	}}
}

func (t *weatherTool) Run(ctx context.Context, call agent.Call) (string, error) {
	var args struct {
		City string `json:"city"`
	}
	if err := json.Unmarshal(call.Arguments, &args); err != nil {
		return "", errors.New("the arguments must be a JSON object")
	}
	city := strings.TrimSpace(args.City)

	q := url.Values{"units": {"metric"}, "appid": {t.key}}
	switch {
	case city != "":
		q.Set("q", city)
	case call.Request.Location != nil:
		q.Set("lat", strconv.FormatFloat(call.Request.Location.Lat, 'f', -1, 64))
		q.Set("lon", strconv.FormatFloat(call.Request.Location.Lon, 'f', -1, 64))
	default:
		return "The user's location is not known. Ask the user which city they want the weather for.", nil
	}
	report, err := t.current(ctx, q)
	// Small models fill city with phrases such as "where the user is". When the
	// location is known, answer for it and say so, in case the city was real.
	if errors.Is(err, errUnknownPlace) && city != "" && call.Request.Location != nil {
		report, err = t.Run(ctx, agent.Call{Arguments: json.RawMessage("{}"), Request: call.Request})
		if err == nil {
			report = fmt.Sprintf("No place called %q was found, so this is for the user's location. %s", city, report)
		}
	}
	return report, err
}

func (t *weatherTool) current(ctx context.Context, q url.Values) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.baseURL+"/data/2.5/weather?"+q.Encode(), nil)
	if err != nil {
		return "", errors.New("could not build the weather request")
	}
	resp, err := t.http.Do(req)
	if err != nil {
		// err quotes the URL, key included, so it is not passed on.
		return "", errors.New("the weather service could not be reached")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return "", errUnknownPlace
	case http.StatusUnauthorized:
		return "", errors.New("the weather service rejected the API key")
	case http.StatusTooManyRequests:
		return "", errors.New("the weather service's rate limit is reached, try again later")
	default:
		return "", fmt.Errorf("the weather service answered %d", resp.StatusCode)
	}

	var w struct {
		Name string `json:"name"`
		Sys  struct {
			Country string `json:"country"`
		} `json:"sys"`
		Weather []struct {
			Description string `json:"description"`
		} `json:"weather"`
		Main *struct {
			Temp      float64 `json:"temp"`
			FeelsLike float64 `json:"feels_like"`
			Humidity  int     `json:"humidity"`
		} `json:"main"`
		Wind struct {
			Speed float64 `json:"speed"`
		} `json:"wind"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&w); err != nil || w.Main == nil {
		return "", errors.New("the weather service sent an unreadable reply")
	}
	place := w.Name
	if place == "" {
		place = "the user's location"
	}
	if w.Sys.Country != "" {
		place += ", " + w.Sys.Country
	}
	conditions := "unknown conditions"
	if len(w.Weather) > 0 {
		conditions = w.Weather[0].Description
	}
	return fmt.Sprintf("Current weather in %s: %s, %.1f°C (feels like %.1f°C), humidity %d%%, wind %.1f m/s.",
		place, conditions, w.Main.Temp, w.Main.FeelsLike, w.Main.Humidity, w.Wind.Speed), nil
}
