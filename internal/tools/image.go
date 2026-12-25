package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"

	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/agent"
	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/gateway"
)

const (
	defaultImageSize = "512x512"
	maxSeed          = 1<<31 - 1
)

func init() {
	register(func(env Env) agent.Tool {
		return &imageTool{gateway: env.Gateway, model: env.Config.ImageModel}
	})
}

// imageEvent is the "image" event of docs/api.md.
type imageEvent struct {
	Type   string `json:"type"`
	B64    string `json:"b64"`
	Prompt string `json:"prompt"`
	Seed   int64  `json:"seed"`
	Size   string `json:"size"`
}

// imageTool is generate_image.
type imageTool struct {
	gateway *gateway.Client
	model   string // used when the request names none
}

func (t *imageTool) Spec() agent.Spec {
	return agent.Spec{Once: true, Function: gateway.Function{
		Name:        "generate_image",
		Description: "Draw one picture and show it to the user. Use it only when the user asks for an image, or for a change to an earlier one.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"prompt": map[string]any{
					"type":        "string",
					"description": "A complete description of the picture. To change an earlier image, repeat its description with the change applied.",
				},
				"seed": map[string]any{
					"type":        "integer",
					"description": "Only when changing an earlier image: the seed it was generated with.",
				},
			},
			"required": []string{"prompt"},
		},
	}}
}

// extraArgs matches sd-server's settings tag, which only this tool may write.
var extraArgs = regexp.MustCompile(`(?s)<sd_cpp_extra_args>.*?(</sd_cpp_extra_args>|$)`)

func (t *imageTool) Run(ctx context.Context, call agent.Call) (string, error) {
	var args struct {
		Prompt string `json:"prompt"`
		Seed   any    `json:"seed"`
	}
	if err := json.Unmarshal(call.Arguments, &args); err != nil {
		return "", errors.New("the arguments must be a JSON object with a 'prompt' string")
	}
	prompt := strings.TrimSpace(extraArgs.ReplaceAllString(args.Prompt, ""))
	if prompt == "" {
		return "", errors.New("'prompt' is required")
	}

	opts := call.Request.Image
	model := opts.Model
	if model == "" {
		model = t.model
	}
	size := opts.Size
	if size == "" {
		size = defaultImageSize
	}
	seed := chooseSeed(opts.Seed, args.Seed)

	tag, err := json.Marshal(map[string]int64{"seed": seed})
	if err != nil {
		return "", err
	}
	b64, err := t.gateway.Image(ctx, gateway.ImageRequest{
		Model: model,
		Size:  size,
		// sd-server reads the seed from this tag and removes it from the prompt.
		Prompt: prompt + " <sd_cpp_extra_args>" + string(tag) + "</sd_cpp_extra_args>",
	})
	if err != nil {
		return "", fmt.Errorf("image generation failed: %w", err)
	}
	call.Emit(imageEvent{Type: "image", B64: b64, Prompt: prompt, Seed: seed, Size: size})
	return fmt.Sprintf("The image was generated with seed %d and is already shown to the user. Reply with one short sentence about it.", seed), nil
}

// chooseSeed prefers the user's seed, then the model's, then a random one.
// Models send numbers as strings at times, so both are accepted.
func chooseSeed(user *int64, model any) int64 {
	if user != nil {
		return *user
	}
	var s string
	switch v := model.(type) {
	case float64:
		s = strconv.FormatFloat(v, 'f', -1, 64)
	case string:
		s = v
	}
	// Zero is taken as "not chosen": models fill it in unasked.
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 && n <= maxSeed {
		return n
	}
	return rand.Int64N(maxSeed)
}
