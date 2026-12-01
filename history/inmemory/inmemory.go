// Package inmemory provides an in-memory History.
package inmemory

import (
	"context"
	"sync"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/history"
)

var _ history.History = (*Store)(nil)

// Store is a mutex-guarded in-memory History.
type Store struct {
	mu   sync.Mutex
	msgs []core.Message
}

// New returns an empty in-memory History.
func New() *Store { return &Store{} }

// Append stores a deep copy of msg.
func (s *Store) Append(ctx context.Context, msg core.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.msgs = append(s.msgs, cloneMessage(msg))
	return nil
}

// Messages returns a deep copy of the transcript.
func (s *Store) Messages(ctx context.Context) ([]core.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]core.Message, len(s.msgs))
	for i, m := range s.msgs {
		out[i] = cloneMessage(m)
	}
	return out, nil
}

func cloneMessage(m core.Message) core.Message {
	out := m
	if m.ToolCalls != nil {
		out.ToolCalls = make([]core.ToolCall, len(m.ToolCalls))
		for i, tc := range m.ToolCalls {
			out.ToolCalls[i] = cloneToolCall(tc)
		}
	}
	return out
}

func cloneToolCall(tc core.ToolCall) core.ToolCall {
	out := tc
	if tc.Args != nil {
		out.Args = append([]byte(nil), tc.Args...)
	}
	return out
}
