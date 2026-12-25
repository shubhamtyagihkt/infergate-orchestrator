// Package gateway is a client for the OpenAI-compatible gateway.
package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// Client calls one gateway.
type Client struct {
	baseURL string
	http    *http.Client
}

// New returns a client. It sets no overall timeout: the gateway bounds each
// backend call and the caller's context cancels the rest.
func New(baseURL string) *Client {
	return &Client{baseURL: baseURL, http: &http.Client{}}
}

// Error is a failure reported by, or while reaching, the gateway.
type Error struct {
	// Status is the HTTP status to report to a client.
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

// post sends body as JSON and returns a 200 response, or an *Error.
func (c *Client) post(ctx context.Context, path string, body any) (*http.Response, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// The error names the gateway's address, which clients need not see.
		return nil, &Error{Status: http.StatusBadGateway, Code: "gateway_unavailable", Message: "the model gateway is unreachable"}
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		return nil, readError(resp)
	}
	return resp, nil
}

func readError(resp *http.Response) *Error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	e := &Error{Status: resp.StatusCode, Code: "gateway_error", Message: fmt.Sprintf("the model gateway answered %d", resp.StatusCode)}
	if e.Status < 400 {
		e.Status = http.StatusBadGateway
	}
	var parsed struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(body, &parsed) != nil {
		return e
	}
	// OpenAI sends an object; some backends send a bare string.
	var detail errorDetail
	var text string
	switch {
	case json.Unmarshal(parsed.Error, &detail) == nil && detail.Message != "":
		e.Message = detail.Message
		if code, ok := detail.Code.(string); ok && code != "" {
			e.Code = code
		}
	case json.Unmarshal(parsed.Error, &text) == nil && text != "":
		e.Message = text
	}
	return e
}

type errorDetail struct {
	Message string `json:"message"`
	Code    any    `json:"code"` // a string in OpenAI, a number in llama.cpp
}
