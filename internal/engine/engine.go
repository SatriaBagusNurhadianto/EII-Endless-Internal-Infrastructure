// Package engine is the internal execution engine. It depends only on core
// and the domain packages; it is not part of the public API.
package engine

import (
	"fmt"
	"time"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/execution"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/history"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/memory"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/tool"
)

const defaultMaxIterations = 10
const defaultMaxToolResult = 100000
const defaultMemoryLimit = 5

// Deps is the engine's dependencies.
type Deps struct {
	Provider      provider.Provider
	Fallbacks     []provider.Provider
	History       history.History
	Memory        memory.Memory
	MemoryLimit   int
	MaxToolResult int
	Tools         *tool.Registry
	Execution     execution.Execution
	MaxIterations int
	SystemPrompt  string
	Model         string
	MaxTokens     int
	ContextBudget int
	Counter       provider.Counter
	Retry         core.RetryPolicy
	ToolTimeout   time.Duration
	EventHandler  func(core.Event)
}

// Engine runs the agent loop.
type Engine struct {
	deps Deps
}

// New validates dependencies and returns an Engine. Provider is required.
func New(deps Deps) (*Engine, error) {
	if deps.Provider == nil {
		return nil, core.ErrNoProvider
	}
	if deps.History == nil {
		deps.History = newMemHistory()
	}
	if deps.Tools == nil {
		deps.Tools = tool.NewRegistry()
	}
	if deps.Execution == nil {
		deps.Execution = execution.Autonomous()
	}
	if deps.Counter == nil {
		deps.Counter = provider.HeuristicCounter{}
	}
	if deps.MaxIterations <= 0 {
		deps.MaxIterations = defaultMaxIterations
	}
	if deps.MaxToolResult <= 0 {
		deps.MaxToolResult = defaultMaxToolResult
	}
	if deps.MemoryLimit <= 0 {
		deps.MemoryLimit = defaultMemoryLimit
	}
	return &Engine{deps: deps}, nil
}

// Close releases the engine. In MVP it is a no-op that does not invalidate any
// provider, history, memory, or tool a Run may be using.
func (e *Engine) Close() error { return nil }

func (e *Engine) providers() []provider.Provider {
	out := make([]provider.Provider, 0, 1+len(e.deps.Fallbacks))
	out = append(out, e.deps.Provider)
	out = append(out, e.deps.Fallbacks...)
	return out
}

// emit calls the event handler, recovering panics into an error.
func (e *Engine) emit(ev core.Event) (err error) {
	if e.deps.EventHandler == nil {
		return nil
	}
	defer func() {
		if rec := recover(); rec != nil {
			err = errPanic(rec)
		}
	}()
	e.deps.EventHandler(ev)
	return nil
}

func errPanic(rec any) error { return fmt.Errorf("eii: panic: %v", rec) }
