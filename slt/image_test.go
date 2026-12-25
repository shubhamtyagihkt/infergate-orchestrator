package slt_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image/png"
	"os"
	"strings"
	"testing"

	"go.versusclub.in/arena"

	"github.com/shubhamtyagihkt/infergate-orchestrator/slt/harness"
)

func imageBody() map[string]any {
	b := body(ollama.Model(), "Draw a picture of a red fox. Use the generate_image tool.")
	b["image"] = map[string]any{"size": "256x256", "seed": 7}
	return b
}

func TestImageBackendDown(t *testing.T) {
	arena.Run(t, []arena.TestCase{{
		Name:   "a failed generation is reported and the model still answers",
		Stubs:  stack("", noImages),
		Action: send(imageBody()),
		Assertions: []arena.Assertion{harness.AssertStream(func(r *harness.StreamResult) error {
			if err := harness.Completed(r); err != nil {
				return err
			}
			if s := r.Statuses("generate_image"); !strings.HasPrefix(s, "running,error") {
				return fmt.Errorf("generate_image statuses %q: %+v", s, r.Of("tool_status"))
			}
			if n := len(r.Of("image")); n != 0 {
				return fmt.Errorf("%d image events", n)
			}
			return nil
		})},
		Cleaners: cleaners(),
	}})
}

func TestImageGeneration(t *testing.T) {
	sd := os.Getenv("SLT_SD_URL")
	if sd == "" {
		t.Skip("SLT_SD_URL is not set: skipping image generation (needs a running sd-server)")
	}
	arena.Run(t, []arena.TestCase{{
		Name:   "the model draws one image with the requested size and seed",
		Stubs:  stack("", sd),
		Action: send(imageBody()),
		Assertions: []arena.Assertion{harness.AssertStream(func(r *harness.StreamResult) error {
			if err := harness.Completed(r); err != nil {
				return err
			}
			if s := r.Statuses("generate_image"); s != "running,done" {
				return fmt.Errorf("generate_image statuses %q: %+v", s, r.Of("tool_status"))
			}
			images := r.Of("image")
			if len(images) != 1 {
				return fmt.Errorf("%d image events, want 1", len(images))
			}
			e := images[0]
			if e.Seed == nil || *e.Seed != 7 || e.Size != "256x256" || e.Prompt == "" || strings.Contains(e.Prompt, "sd_cpp") {
				return fmt.Errorf("image event: seed %v, size %q, prompt %q", e.Seed, e.Size, e.Prompt)
			}
			data, err := base64.StdEncoding.DecodeString(e.B64)
			if err != nil {
				return err
			}
			cfg, err := png.DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.Width != 256 || cfg.Height != 256 {
				return fmt.Errorf("png %dx%d: %v", cfg.Width, cfg.Height, err)
			}
			return nil
		})},
		Cleaners: cleaners(),
	}})
}
