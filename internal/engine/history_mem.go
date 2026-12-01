package engine

import (
	"context"
	"sync"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/history"
)

// memHistory is a minimal in-memory fallback so the engine does not depend on
// a built-in implementation package. Not part of the public API.
type memHistory struct {
	mu   sync.Mutex
	msgs []core.Message
}

func newMemHistory() history.History { return &memHistory{} }

func (m *memHistory) Append(ctx context.Context, msg core.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.msgs = append(m.msgs, cloneMessage(msg))
	return nil
}

func (m *memHistory) Messages(ctx context.Context) ([]core.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]core.Message, len(m.msgs))
	for i, msg := range m.msgs {
		out[i] = cloneMessage(msg)
	}
	return out, nil
}

func cloneMessage(msg core.Message) core.Message {
	out := msg
	if msg.ToolCalls != nil {
		out.ToolCalls = make([]core.ToolCall, len(msg.ToolCalls))
		for i, tc := range msg.ToolCalls {
			cp := tc
			if tc.Args != nil {
				cp.Args = append([]byte(nil), tc.Args...)
			}
			out.ToolCalls[i] = cp
		}
	}
	return out
}
