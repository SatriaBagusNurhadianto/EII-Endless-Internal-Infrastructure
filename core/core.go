// Package core holds shared domain types and sentinel errors used across EII.
// It is a leaf package: it imports only the standard library.
package core

import (
	"encoding/json"
	"errors"
	"time"
)

// Role is the author of a message.
type Role string

// Message roles.
const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// Message is a single conversation message.
type Message struct {
	Role       Role
	Content    string
	ToolCalls  []ToolCall
	ToolCallID string
	Name       string
}

// ToolCall is a tool invocation requested by the model.
type ToolCall struct {
	ID   string
	Name string
	Args json.RawMessage
}

// EventType identifies the kind of Event.
type EventType string

// Event types.
const (
	EventRunStarted        EventType = "run_started"
	EventTextDelta         EventType = "text_delta"
	EventToolCall          EventType = "tool_call"
	EventToolStarted       EventType = "tool_started"
	EventToolResult        EventType = "tool_result"
	EventContextTruncated  EventType = "context_truncated"
	EventRunCompleted      EventType = "run_completed"
	EventError             EventType = "error"
	EventUsage             EventType = "usage"
)

// Event is a single struct on purpose. ToolCall and Message are nil unless the
// event carries them. Usage is nil unless a streaming provider reports it.
type Event struct {
	Type     EventType
	Text     string
	ToolCall *ToolCall
	Message  *Message
	Err      error
	Provider string
	Usage    *Usage
}

// Request is a provider completion request.
type Request struct {
	Messages  []Message
	Tools     []ToolSpec
	Model     string
	MaxTokens int
}

// Response is a provider completion response.
type Response struct {
	Message Message
	Usage   *Usage // nil = usage unavailable; non-nil zero = reported zero
}

// Usage reports token accounting from the provider.
type Usage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

// Capabilities describes what a provider supports.
type Capabilities struct {
	Streaming   bool
	ToolCalling bool
	MaxContext  int // 0 = unknown
}

// ToolSpec is a tool advertised to the provider.
type ToolSpec struct {
	Name        string
	Description string
	Parameters  json.RawMessage // JSON Schema
}

// RunResult is the outcome of a single Agent.Run.
type RunResult struct {
	Text       string
	Messages   []Message // only messages produced by this run
	Usage      *Usage // nil = total usage unknown; non-nil zero = known zero total
	Iterations int
	Truncated  bool
	// Stopped is true when the loop ended because Execution.Continue returned
	// false (strategy) or the iteration cap was reached, not because the model
	// finished without tool calls. Tool calls are always executed first.
	Stopped bool
}

// LoopState is passed to Execution.Continue.
type LoopState struct {
	Iterations    int
	MaxIterations int
	LastToolCalls int
}

// RetryPolicy controls provider retry. Attempts is total tries per provider.
type RetryPolicy struct {
	Attempts int           // default 3
	Backoff  time.Duration // base backoff; default 200ms, exponential, capped
}

// Sentinel errors.
var (
	// ErrStreamAborted marks an error raised by the consumer's event handler
	// to stop a stream. The engine never retries or falls back on it.
	ErrStreamAborted    = errors.New("eii: stream aborted by consumer")
	ErrRepeatedToolCall = errors.New("eii: repeated identical tool-call batch")
	ErrContextOverflow  = errors.New("eii: request exceeds context budget")
	ErrNoProvider       = errors.New("eii: no provider configured")
	ErrAgentClosed      = errors.New("eii: agent is closed")
)
