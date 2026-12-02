package provider

import (
	"context"
	"strings"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
)

// CompleteFromStream lets a streaming-only provider satisfy Provider. It
// aggregates EventTextDelta into content and EventToolCall into ToolCalls, and
// returns any error from the stream unchanged.
func CompleteFromStream(ctx context.Context, s Streamer, req *core.Request) (*core.Response, error) {
	var text strings.Builder
	var calls []core.ToolCall
	var usage *core.Usage
	err := s.Stream(ctx, req, func(ev core.Event) error {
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
		return nil, err
	}
	return &core.Response{
		Message: core.Message{Role: core.RoleAssistant, Content: text.String(), ToolCalls: calls},
		Usage:   usage,
	}, nil
}

// HeuristicCounter is the default Counter. It counts bytes/4 for message
// content and tool-call arguments, plus fixed structural overhead: 8 base,
// 4 per message, 4 per tool call, 8 per tool spec. Approximate.
type HeuristicCounter struct{}

// CountRequest implements Counter.
func (HeuristicCounter) CountRequest(req *core.Request) int {
	if req == nil {
		return 8
	}
	total := 8
	for _, m := range req.Messages {
		total += 4 + len(m.Content)/4
		for _, tc := range m.ToolCalls {
			total += 4 + len(tc.Args)/4
		}
	}
	for _, t := range req.Tools {
		total += 8 + len(t.Parameters)/4
	}
	return total
}
