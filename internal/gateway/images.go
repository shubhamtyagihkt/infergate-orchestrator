package gateway

import (
	"context"
	"encoding/json"
	"net/http"
)

// ImageRequest asks for one PNG.
type ImageRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Size   string `json:"size"`
}

// Image generates a picture and returns it base64 encoded.
func (c *Client) Image(ctx context.Context, req ImageRequest) (string, error) {
	resp, err := c.post(ctx, "/v1/images/generations", struct {
		ImageRequest
		OutputFormat string `json:"output_format"`
	}{req, "png"})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		Data []struct {
			B64 string `json:"b64_json"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", &Error{Status: http.StatusBadGateway, Code: "gateway_error", Message: "the image backend sent an unreadable reply"}
	}
	if len(out.Data) == 0 || out.Data[0].B64 == "" {
		return "", &Error{Status: http.StatusBadGateway, Code: "gateway_error", Message: "the image backend returned no image"}
	}
	return out.Data[0].B64, nil
}
