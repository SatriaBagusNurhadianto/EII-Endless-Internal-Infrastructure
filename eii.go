// Package eii is the high-level agent harness facade. A developer configures
// an agent and calls Run; the internal engine is not part of the public API.
package eii

import (
	"context"
	"sync"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/internal/engine"
	
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/tool"
)

// Agent is a configured, concurrency-safe agent.
type Agent struct {
	engine *engine.Engine

	mu     sync.Mutex
	closed bool

	sem chan struct{}

	closeOnce sync.Once
	closeErr  error
}

// NewAgent applies options over defaults, requires a provider, and builds the
// internal engine. The provider must be set (core.ErrNoProvider).
func NewAgent(opts ...Option) (*Agent, error) {
	cfg := defaultConfig()
	for _, o := range opts {
		if o == nil {
			continue
		}
		if err := o(&cfg); err != nil {
			return nil, err
		}
	}
	if cfg.Provider == nil {
		return nil, core.ErrNoProvider
	}

	registry := tool.NewRegistry(cfg.Tools...)

	deps := engine.Deps{
		Provider:      cfg.Provider,
		Fallbacks:     cfg.Fallbacks,
		History:       cfg.History,
		Memory:        cfg.Memory,
		MemoryLimit:   cfg.MemoryLimit,
		MaxToolResult: cfg.MaxToolResult,
		Tools:         registry,
		Execution:     cfg.Execution,
		MaxIterations: cfg.MaxIterations,
		SystemPrompt:  cfg.SystemPrompt,
		Model:         cfg.Model,
		MaxTokens:     cfg.MaxTokens,
		ContextBudget: cfg.ContextBudget,
		Counter:       cfg.Counter,
		Retry:         cfg.Retry,
		ToolTimeout:   cfg.ToolTimeout,
		EventHandler:  cfg.EventHandler,
	}

	e, err := engine.New(deps)
	if err != nil {
		return nil, err
	}

	return &Agent{engine: e, sem: make(chan struct{}, 1)}, nil
}

// Run executes one agent run.
//
// Admission/linearization (see spec §7.7): ctx.Err() checked before admission;
// a fast closed check; size-1 semaphore acquired with select on ctx.Done();
// ctx.Err() checked again after the semaphore; closed re-checked under mu and
// admission committed; deferred semaphore release always runs.
func (a *Agent) Run(ctx context.Context, input string) (*core.RunResult, error) {
	// before admission
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return nil, core.ErrAgentClosed
	}
	a.mu.Unlock()

	// acquire semaphore; a waiting caller can be cancelled
	select {
	case a.sem <- struct{}{}:
		defer func() { <-a.sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	// after semaphore obtained
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// re-check closed; commit admission
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return nil, core.ErrAgentClosed
	}
	a.mu.Unlock()

	return a.engine.Run(ctx, input)
}

// Close shuts down the agent. Idempotent and concurrency-safe. Returns
// immediately; does not wait for or cancel an in-flight Run. engine.Close is
// called exactly once; the stored result is returned on repeated/concurrent
// calls. Never returns core.ErrAgentClosed. (Close() error.)
func (a *Agent) Close() error {
	a.closeOnce.Do(func() {
		a.mu.Lock()
		a.closed = true
		a.mu.Unlock()
		a.closeErr = a.engine.Close()
	})
	return a.closeErr
}
