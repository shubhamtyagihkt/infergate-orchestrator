package gateway

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestImage(t *testing.T) {
	tests := []struct {
		name, body, want string
		status           int
		wantErr          bool
	}{
		{"image", `{"data":[{"b64_json":"cG5n"}]}`, "cG5n", 200, false},
		{"empty", `{"data":[]}`, "", 200, true},
		{"garbage", `x`, "", 200, true},
		{"backend error", `{"error":{"message":"down"}}`, "", 502, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got map[string]string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewDecoder(r.Body).Decode(&got)
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer srv.Close()
			b64, err := New(srv.URL).Image(context.Background(), ImageRequest{Model: "m", Prompt: "p", Size: "64x64"})
			if b64 != tt.want || (err != nil) != tt.wantErr {
				t.Errorf("got %q, %v", b64, err)
			}
			if got["model"] != "m" || got["prompt"] != "p" || got["size"] != "64x64" || got["output_format"] != "png" {
				t.Errorf("request = %v", got)
			}
		})
	}
}
