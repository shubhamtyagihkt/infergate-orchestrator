package tools

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/agent"
	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/config"
)

const testKey = "test-key-not-real"

const weatherBody = `{"name":"Pune","sys":{"country":"IN"},"weather":[{"description":"clear sky"}],
"main":{"temp":28.04,"feels_like":29,"humidity":40},"wind":{"speed":2.5}}`

func runWeather(t *testing.T, baseURL, args string, loc *agent.Location) (string, error) {
	t.Helper()
	return newWeatherTool(baseURL, testKey).Run(context.Background(), agent.Call{
		Arguments: json.RawMessage(args),
		Request:   &agent.Request{Location: loc},
	})
}

func TestWeatherTool(t *testing.T) {
	var got url.Values
	status, body := 200, weatherBody
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		if r.URL.Path != "/data/2.5/weather" {
			status = 500
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()

	here := &agent.Location{Lat: 18.5, Lon: -73.9}
	const report = "Current weather in Pune, IN: clear sky, 28.0°C (feels like 29.0°C), humidity 40%, wind 2.5 m/s."
	tests := []struct {
		name    string
		args    string
		loc     *agent.Location
		status  int
		body    string
		query   map[string]string
		want    string
		wantErr string
	}{
		{name: "city wins over location", args: `{"city":"Pune"}`, loc: here, want: report, query: map[string]string{"q": "Pune", "lat": ""}},
		{name: "location", args: `{}`, loc: here, want: report, query: map[string]string{"lat": "18.5", "lon": "-73.9", "q": ""}},
		{name: "neither", args: `{"city":" "}`, want: "Ask the user which city"},
		{name: "unknown city", args: `{"city":"x"}`, status: 404, wantErr: "does not know"},
		{name: "bad key", args: `{"city":"x"}`, status: 401, wantErr: "rejected the API key"},
		{name: "rate limit", args: `{"city":"x"}`, status: 429, wantErr: "rate limit"},
		{name: "server error", args: `{"city":"x"}`, status: 503, wantErr: "answered 503"},
		{name: "redirect is not followed", args: `{"city":"x"}`, status: 302, wantErr: "answered 302"},
		{name: "garbage", args: `{"city":"x"}`, body: "{}", wantErr: "unreadable"},
		{name: "bad arguments", args: `[`, wantErr: "JSON object"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, status, body = nil, 200, weatherBody
			if tt.status != 0 {
				status = tt.status
			}
			if tt.body != "" {
				body = tt.body
			}
			result, err := runWeather(t, srv.URL, tt.args, tt.loc)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err != nil || !strings.Contains(result, tt.want) {
				t.Fatalf("result %q, err %v", result, err)
			}
			for k, v := range tt.query {
				if got.Get(k) != v {
					t.Errorf("query %s = %q, want %q", k, got.Get(k), v)
				}
			}
			if got != nil && (got.Get("units") != "metric" || got.Get("appid") != testKey) {
				t.Errorf("units or key not sent")
			}
		})
	}
}

func TestWeatherErrorsHideTheKey(t *testing.T) {
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	for _, baseURL := range []string{down.URL, "http://[bad"} {
		_, err := runWeather(t, baseURL, `{"city":"x"}`, nil)
		if err == nil || strings.Contains(err.Error(), testKey) || strings.Contains(err.Error(), "appid") {
			t.Errorf("err = %v", err)
		}
	}
}

func TestWeatherOfferedOnlyWithKey(t *testing.T) {
	offered := func(key string) bool {
		for _, tool := range All(Env{Config: config.Config{OpenWeatherKey: key}}) {
			if tool.Spec().Name == "get_weather" {
				return true
			}
		}
		return false
	}
	if offered("") || !offered(testKey) {
		t.Error("get_weather must be offered exactly when a key is set")
	}
}

func TestWeatherUnknownCityFallsBackToLocation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("q") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = io.WriteString(w, weatherBody)
	}))
	defer srv.Close()

	got, err := runWeather(t, srv.URL, `{"city":"where the user is"}`, &agent.Location{Lat: 18.5, Lon: 73.9})
	if err != nil || !strings.Contains(got, `No place called "where the user is"`) || !strings.Contains(got, "Pune, IN") {
		t.Fatalf("result %q, err %v", got, err)
	}
}
