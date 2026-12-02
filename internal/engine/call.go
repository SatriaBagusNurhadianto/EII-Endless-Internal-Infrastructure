package engine

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
)

// sleep is a package var for testing.
var sleep = func(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		select {
		case <-ctx.Done():
			return false
		default:
			return true
		}
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

const maxBackoff = 30 * time.Second

// call runs the provider chain with bounded retry + fallback. Request
// assembly is per provider candidate via buildReq (capability + context limits
// differ). A provider that cannot accept the request is skipped. emit is called
// synchronously; an emit error aborts the attempt and is not retried.
func call(ctx context.Context, providers []provider.Provider, retry core.RetryPolicy, emit func(core.Event) error, buildReq func(provider.Provider) (*core.Request, error)) (*core.Response, error) {
	attempts := retry.Attempts
	if attempts <= 0 {
		attempts = 3
	}
	backoff := retry.Backoff
	if backoff < 0 {
		backoff = 0
	}

	var lastErr error
	for _, p := range providers {
		if p == nil {
			continue
		}
		req, err := buildReq(p)
		if err != nil {
			lastErr = err
			continue // provider can't accept this request (e.g. context overflow)
		}
		if !isCompatible(p, req) {
			lastErr = fmt.Errorf("eii: provider %s incompatible with request", p.Name())
			continue // skip; do not drop tools or transform transcript
		}
		for attempt := 1; attempt <= attempts; attempt++ {
			resp, eventsEmitted, err := complete(ctx, p, req, emit)
			if err == nil {
				if resp == nil {
					return nil, fmt.Errorf("eii: provider %s returned nil response", p.Name())
				}
				return resp, nil
			}
			lastErr = err
			if errors.Is(err, core.ErrStreamAborted) {
				return nil, err
			}
			if ctx.Err() != nil {
				return nil, err
			}
			if eventsEmitted > 0 {
				return nil, err
			}
			if !provider.IsRetryable(err) {
				break
			}
			if !sleep(ctx, backoffFor(backoff, attempt)) {
				return nil, ctx.Err()
			}
		}
	}
	return nil, lastErr
}

func complete(ctx context.Context, p provider.Provider, req *core.Request, emit func(core.Event) error) (*core.Response, int, error) {
	eventsEmitted := 0
	emitEvent := func(ev core.Event) error {
		eventsEmitted++
		if emit != nil {
			return emit(ev)
		}
		return nil
	}

	if p.Capabilities().Streaming {
		if s, ok := p.(provider.Streamer); ok {
			var text strings.Builder
			var calls []core.ToolCall
			var usage *core.Usage
			err := s.Stream(ctx, req, func(ev core.Event) error {
				if err := emitEvent(ev); err != nil {
					return err
				}
				switch ev.Type {
				case core.EventTextDelta:
					text.WriteString(ev.Text)
				case core.EventToolCall:
					if ev.ToolCall != nil {
						calls = append(calls, *ev.ToolCall)
					}
				}
				if ev.Usage != nil {
					usage = ev.Usage
				}
				return nil
			})
			if err != nil {
				return nil, eventsEmitted, err
			}
			resp := &core.Response{Message: core.Message{Role: core.RoleAssistant, Content: text.String(), ToolCalls: calls}, Usage: usage}
			return resp, eventsEmitted, nil
		}
	}

	resp, err := p.Complete(ctx, req)
	if err != nil {
		return nil, eventsEmitted, err
	}
	if resp == nil {
		return nil, eventsEmitted, fmt.Errorf("eii: provider %s returned nil response", p.Name())
	}
	if emit != nil {
		if err := emitEvent(core.Event{Type: core.EventTextDelta, Text: resp.Message.Content, Provider: p.Name()}); err != nil {
			return nil, eventsEmitted, err
		}
		for i := range resp.Message.ToolCalls {
			if err := emitEvent(core.Event{Type: core.EventToolCall, ToolCall: &resp.Message.ToolCalls[i], Provider: p.Name()}); err != nil {
				return nil, eventsEmitted, err
			}
		}
	}
	return resp, eventsEmitted, nil
}

// isCompatible checks capability + request content. A provider that does not
// support tool calling cannot accept a request carrying tools or a transcript
// with tool interactions; it is skipped, not silently transformed.
func isCompatible(p provider.Provider, req *core.Request) bool {
	if p.Capabilities().ToolCalling {
		return true
	}
	if len(req.Tools) > 0 {
		return false
	}
	for _, m := range req.Messages {
		if m.Role == core.RoleTool {
			return false
		}
		if m.Role == core.RoleAssistant && len(m.ToolCalls) > 0 {
			return false
		}
	}
	return true
}

func backoffFor(base time.Duration, attempt int) time.Duration {
	if base <= 0 {
		return 0
	}
	d := base
	for i := 1; i < attempt; i++ {
		d *= 2
		if d >= maxBackoff {
			d = maxBackoff
			break
		}
	}
	if d > maxBackoff {
		d = maxBackoff
	}
	jitter := (rand.Float64()*2 - 1) * 0.1
	d = time.Duration(float64(d) * (1 + jitter))
	if d < 0 {
		d = 0
	}
	return d
}
