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

// call runs provider chain with bounded retry + fallback. See spec §8.2.
func call(ctx context.Context, providers []provider.Provider, req *core.Request, retry core.RetryPolicy, emit func(core.Event)) (*core.Response, error) {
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

func complete(ctx context.Context, p provider.Provider, req *core.Request, emit func(core.Event)) (*core.Response, int, error) {
	eventsEmitted := 0
	emitEvent := func(ev core.Event) error {
		eventsEmitted++
		if emit != nil {
			emit(ev)
		}
		return nil
	}

	capable := p.Capabilities()
	if capable.Streaming {
		if s, ok := p.(provider.Streamer); ok {
			var text strings.Builder
			var calls []core.ToolCall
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
				return nil
			})
			if err != nil {
				return nil, eventsEmitted, err
			}
			resp := &core.Response{Message: core.Message{Role: core.RoleAssistant, Content: text.String(), ToolCalls: calls}}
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
	// non-streaming: emit one text delta + tool calls
	if emit != nil {
		eventsEmitted++
		emit(core.Event{Type: core.EventTextDelta, Text: resp.Message.Content, Provider: p.Name()})
		for i := range resp.Message.ToolCalls {
			eventsEmitted++
			emit(core.Event{Type: core.EventToolCall, ToolCall: &resp.Message.ToolCalls[i], Provider: p.Name()})
		}
	}
	return resp, eventsEmitted, nil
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
	// ±10% jitter
	jitter := 0.0
	if d > 0 {
		jitter = (rand.Float64()*2 - 1) * 0.1
	}
	d = time.Duration(float64(d) * (1 + jitter))
	if d < 0 {
		d = 0
	}
	return d
}
