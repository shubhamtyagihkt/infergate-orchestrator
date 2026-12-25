// Package tools holds the tools offered to the model, one per file. A file
// adds its tool by calling register from init.
package tools

import (
	"cmp"
	"slices"

	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/agent"
	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/config"
	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/gateway"
)

// Env is what a tool may be built from.
type Env struct {
	Config  config.Config
	Gateway *gateway.Client
}

// factory builds a tool, or returns nil if it cannot be offered.
type factory func(Env) agent.Tool

var factories []factory

func register(f factory) { factories = append(factories, f) }

// All returns the tools that can be offered, ordered by name.
func All(env Env) []agent.Tool {
	var tools []agent.Tool
	for _, f := range factories {
		if t := f(env); t != nil {
			tools = append(tools, t)
		}
	}
	slices.SortFunc(tools, func(a, b agent.Tool) int { return cmp.Compare(a.Spec().Name, b.Spec().Name) })
	return tools
}
