package provider

import (
	"context"
	"errors"
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
)

type scriptedStreamer struct {
	events []core.Event
	err    error
}

func (s scriptedStreamer) Stream(_ context.Context, _ *core.Request, handle func(core.Event) error) error {
	for _, ev := range s.events {
		if err := handle(ev); err != nil {
			return err
		}
	}
	return s.err
}

func TestCompleteFromStreamAggregates(t *testing.T) {
	s := scriptedStreamer{events: []core.Event{
		{Type: core.EventTextDelta, Text: "hello "},
		{Type: core.EventTextDelta, Text: "world"},
		{Type: core.EventToolCall, ToolCall: &core.ToolCall{ID: "1", Name: "read", Args: []byte(`{"p":"x"}`)}},
	}}
	resp, err := CompleteFromStream(context.Background(), s, &core.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Message.Content != "hello world" {
		t.Fatalf("content = %q", resp.Message.Content)
	}
	if len(resp.Message.ToolCalls) != 1 || resp.Message.ToolCalls[0].ID != "1" {
		t.Fatalf("tool calls = %+v", resp.Message.ToolCalls)
	}
}

func TestCompleteFromStreamPropagatesStreamerError(t *testing.T) {
	want := errors.New("stop")
	_, err := CompleteFromStream(context.Background(), abortStreamer{err: want}, &core.Request{})
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

type abortStreamer struct{ err error }

func (a abortStreamer) Stream(ctx context.Context, _ *core.Request, handle func(core.Event) error) error {
	if err := handle(core.Event{Type: core.EventTextDelta, Text: "x"}); err != nil {
		return err
	}
	return a.err
}

func TestHeuristicCounterEmptyRequest(t *testing.T) {
	if got := (HeuristicCounter{}).CountRequest(&core.Request{}); got != 8 {
		t.Fatalf("empty request = %d, want 8 (base overhead)", got)
	}
}

func TestCompleteFromStreamUsageSemantics(t *testing.T) {
	// unknown usage -> nil
	resp, err := CompleteFromStream(context.Background(), scriptedStreamer{events: []core.Event{{Type: core.EventTextDelta, Text: "x"}}}, &core.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Usage != nil {
		t.Fatalf("unknown usage must be nil, got %+v", resp.Usage)
	}

	// reported zero -> non-nil zero
	resp, err = CompleteFromStream(context.Background(), scriptedStreamer{events: []core.Event{
		{Type: core.EventUsage, Usage: &core.Usage{PromptTokens: 0, CompletionTokens: 0, TotalTokens: 0}},
	}}, &core.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Usage == nil || resp.Usage.TotalTokens != 0 {
		t.Fatalf("reported zero usage must be non-nil zero, got %+v", resp.Usage)
	}

	// reported nonzero
	resp, err = CompleteFromStream(context.Background(), scriptedStreamer{events: []core.Event{
		{Type: core.EventUsage, Usage: &core.Usage{PromptTokens: 1, CompletionTokens: 2, TotalTokens: 3}},
	}}, &core.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Usage == nil || resp.Usage.TotalTokens != 3 {
		t.Fatalf("nonzero usage = %+v", resp.Usage)
	}
}
