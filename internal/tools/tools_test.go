package tools

import (
	"context"
	"testing"

	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/agent"
	"github.com/shubhamtyagihkt/infergate-orchestrator/internal/gateway"
)

type named string

func (n named) Spec() agent.Spec {
	return agent.Spec{Function: gateway.Function{Name: string(n)}}
}
func (named) Run(context.Context, agent.Call) (string, error) { return "", nil }

func TestAll(t *testing.T) {
	saved := factories
	t.Cleanup(func() { factories = saved })
	factories = nil
	register(func(Env) agent.Tool { return named("b") })
	register(func(Env) agent.Tool { return nil })
	register(func(Env) agent.Tool { return named("a") })

	got := All(Env{})
	if len(got) != 2 || got[0].Spec().Name != "a" || got[1].Spec().Name != "b" {
		t.Errorf("got %v", got)
	}
}
