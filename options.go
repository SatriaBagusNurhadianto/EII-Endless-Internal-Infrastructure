package eii

import (
	"errors"
	"time"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/execution"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/history"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/memory"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/tool"
)

// Config is the fully-populated agent configuration.
type Config struct {
	Provider      provider.Provider
	Fallbacks     []provider.Provider
	Model         string
	MaxTokens     int
	SystemPrompt  string
	Tools         []tool.Tool
	History       history.History
	Memory        memory.Memory
	MemoryLimit   int
	MaxToolResult int
	Execution     execution.Execution
	MaxIterations int
	ContextBudget int
	Counter       provider.Counter
	Retry         core.RetryPolicy
	ToolTimeout   time.Duration
	EventHandler  func(core.Event)
}

// Option mutates a Config. Returning an error aborts NewAgent.
type Option func(*Config) error

func defaultConfig() Config {
	return Config{
		MaxIterations: 10,
		MemoryLimit:   5,
		MaxToolResult: 100000,
		Execution:     execution.Autonomous(),
		Counter:       provider.HeuristicCounter{},
		Retry:         core.RetryPolicy{Attempts: 3, Backoff: 200 * time.Millisecond},
	}
}

// WithProvider sets the primary provider and optional ordered fallbacks.
func WithProvider(p provider.Provider, fallback ...provider.Provider) Option {
	return func(c *Config) error {
		if p == nil {
			return errNilProvider
		}
		c.Provider = p
		c.Fallbacks = append(c.Fallbacks, fallback...)
		return nil
	}
}

// WithModel sets a global model override; otherwise the provider's own model is used.
func WithModel(s string) Option { return func(c *Config) error { c.Model = s; return nil } }

// WithMaxTokens sets a max-output-token hint.
func WithMaxTokens(n int) Option {
	return func(c *Config) error { c.MaxTokens = n; return nil }
}

// WithSystemPrompt sets the system prompt.
func WithSystemPrompt(s string) Option { return func(c *Config) error { c.SystemPrompt = s; return nil } }

// WithTools registers tools.
func WithTools(tools ...tool.Tool) Option {
	return func(c *Config) error {
		c.Tools = append(c.Tools, tools...)
		return nil
	}
}

// WithHistory sets the conversation transcript store.
func WithHistory(h history.History) Option { return func(c *Config) error { c.History = h; return nil } }

// WithMemory sets long-term memory.
func WithMemory(m memory.Memory) Option { return func(c *Config) error { c.Memory = m; return nil } }

// WithMemoryLimit sets recalled-memory count.
func WithMemoryLimit(n int) Option {
	return func(c *Config) error {
		if n < 0 {
			return errInvalid
		}
		c.MemoryLimit = n
		return nil
	}
}

// WithMaxToolResult caps a tool result's length.
func WithMaxToolResult(n int) Option {
	return func(c *Config) error {
		if n < 0 {
			return errInvalid
		}
		c.MaxToolResult = n
		return nil
	}
}

// WithExecution sets the execution strategy.
func WithExecution(e execution.Execution) Option {
	return func(c *Config) error {
		if e == nil {
			return errInvalid
		}
		c.Execution = e
		return nil
	}
}

// WithMaxIterations caps loop iterations.
func WithMaxIterations(n int) Option {
	return func(c *Config) error {
		if n <= 0 {
			return errInvalid
		}
		c.MaxIterations = n
		return nil
	}
}

// WithContextBudget sets the token budget; 0 = derive from provider MaxContext.
func WithContextBudget(tokens int) Option {
	return func(c *Config) error {
		if tokens < 0 {
			return errInvalid
		}
		c.ContextBudget = tokens
		return nil
	}
}

// WithCounter sets the token counter.
func WithCounter(counter provider.Counter) Option {
	return func(c *Config) error {
		if counter == nil {
			return errInvalid
		}
		c.Counter = counter
		return nil
	}
}

// WithRetry sets per-provider retry. attempts > 0; backoff >= 0.
func WithRetry(attempts int, backoff time.Duration) Option {
	return func(c *Config) error {
		if attempts <= 0 || backoff < 0 {
			return errInvalid
		}
		c.Retry = core.RetryPolicy{Attempts: attempts, Backoff: backoff}
		return nil
	}
}

// WithToolTimeout sets a per-tool timeout; 0 = none.
func WithToolTimeout(d time.Duration) Option {
	return func(c *Config) error {
		if d < 0 {
			return errInvalid
		}
		c.ToolTimeout = d
		return nil
	}
}

// WithEventHandler sets a synchronous, non-blocking event handler.
func WithEventHandler(fn func(core.Event)) Option {
	return func(c *Config) error { c.EventHandler = fn; return nil }
}

var (
	errNilProvider = errors.New("eii: provider is nil")
	errInvalid     = errors.New("eii: invalid option value")
)
