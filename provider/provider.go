// Package provider defines the LLM provider abstraction. It depends only on
// core and the standard library.
package provider

import (
	"context"
	"errors"
	"fmt"
	"net"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
)

// Provider is an LLM backend. Complete is mandatory; streaming is optional.
type Provider interface {
	Name() string
	Capabilities() core.Capabilities
	Complete(ctx context.Context, req *core.Request) (*core.Response, error)
}

// Streamer is optional. A provider that can stream implements it; the engine
// uses it when Capabilities.Streaming is true and the assertion succeeds.
// Returning an error from handle aborts the stream and is returned unchanged.
type Streamer interface {
	Stream(ctx context.Context, req *core.Request, handle func(core.Event) error) error
}

// Counter accounts for a whole request. A provider with its own tokenizer
// implements it.
type Counter interface {
	CountRequest(req *core.Request) int
}

// StatusError carries an HTTP status so retry decisions are explicit.
type StatusError struct {
	Provider   string
	StatusCode int
	Err        error
}

// Error implements error.
func (e *StatusError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("provider %s: status %d: %v", e.Provider, e.StatusCode, e.Err)
	}
	return fmt.Sprintf("provider %s: status %d", e.Provider, e.StatusCode)
}

// Unwrap returns the underlying error.
func (e *StatusError) Unwrap() error { return e.Err }

// TransportError wraps a network/transport failure. Providers must wrap
// transport errors so retry decisions are not string matching.
type TransportError struct {
	Provider string
	Err      error
}

// Error implements error.
func (e *TransportError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("provider %s: transport: %v", e.Provider, e.Err)
	}
	return fmt.Sprintf("provider %s: transport error", e.Provider)
}

// Unwrap returns the underlying error.
func (e *TransportError) Unwrap() error { return e.Err }

// IsRetryable reports whether err is safe to retry: transport errors, 429,
// and 5xx. It also sniffs net.Error. False for context cancellation/deadline
// and other 4xx.
func IsRetryable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var se *StatusError
	if errors.As(err, &se) {
		return se.StatusCode == 429 || se.StatusCode >= 500
	}
	var te *TransportError
	if errors.As(err, &te) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return ne.Timeout() || ne.Temporary()
	}
	return false
}
