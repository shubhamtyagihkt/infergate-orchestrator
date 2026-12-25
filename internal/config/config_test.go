package config

import (
	"io"
	"testing"
)

func TestParse(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	tests := []struct {
		name    string
		args    []string
		env     map[string]string
		want    Config
		wantErr bool
	}{
		{
			name: "defaults",
			want: Config{Listen: "127.0.0.1:8090", GatewayURL: "http://localhost:8080", MaxSteps: 5, ImageModel: "z-image-turbo", OpenWeatherURL: "https://api.openweathermap.org"},
		},
		{
			name: "environment",
			env:  map[string]string{"ORCHESTRATOR_LISTEN": "127.0.0.1:1", "GATEWAY_URL": "http://gw:2/", "OPENWEATHER_API_KEY": " k\n"},
			want: Config{Listen: "127.0.0.1:1", GatewayURL: "http://gw:2", MaxSteps: 5, ImageModel: "z-image-turbo", OpenWeatherURL: "https://api.openweathermap.org", OpenWeatherKey: "k"},
		},
		{
			name: "flags win",
			args: []string{"-listen", "127.0.0.1:3", "-gateway", "https://gw:4"},
			env:  map[string]string{"ORCHESTRATOR_LISTEN": "127.0.0.1:1", "GATEWAY_URL": "http://gw:2"},
			want: Config{Listen: "127.0.0.1:3", GatewayURL: "https://gw:4", MaxSteps: 5, ImageModel: "z-image-turbo", OpenWeatherURL: "https://api.openweathermap.org"},
		},
		{name: "gateway without scheme", args: []string{"-gateway", "gw:4"}, wantErr: true},
		{name: "too few steps", args: []string{"-max-steps", "1"}, wantErr: true},
		{name: "unknown flag", args: []string{"-nope"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.args, env(tt.env), io.Discard)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
