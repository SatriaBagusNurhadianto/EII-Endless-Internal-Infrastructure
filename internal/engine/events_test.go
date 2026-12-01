package engine

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/execution"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/history/inmemory"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/tool"
)

func newPanicEngine(t *testing.T, p provider.Provider, handler func(core.Event)) *Engine {
	t.Helper()
	e, err := New(Deps{Provider: p, History: inmemory.New(), Execution: execution.Autonomous(), MaxIterations: 5, Tools: tool.NewRegistry(), EventHandler: handler})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestEventHandlerPanicRecoveredAndReturned(t *testing.T) {
	p := &fakeProvider{name: "f", responses: []*core.Response{{Message: core.Message{Role: core.RoleAssistant, Content: "x"}}}}
	e := newPanicEngine(t, p, func(core.Event) { panic("boom") })
	_, err := e.Run(context.Background(), "hi")
	if err == nil || !strings.Contains(err.Error(), "panic") {
		t.Fatalf("handler panic must be recovered + returned, err=%v", err)
	}
}

func TestEventRunCompletedHandlerPanicReturnedNoRecursion(t *testing.T) {
	p := &fakeProvider{name: "f", responses: []*core.Response{{Message: core.Message{Role: core.RoleAssistant, Content: "x"}}}}
	var eventCount int
	e := newPanicEngine(t, p, func(ev core.Event) {
		eventCount++
		if ev.Type == core.EventRunCompleted {
			panic("completed-panic")
		}
	})
	_, err := e.Run(context.Background(), "hi")
	if err == nil {
		t.Fatal("EventRunCompleted handler panic must be returned")
	}
	// no recursive event emission: EventError emitted once, not looping
	if eventCount > 10 {
		t.Fatalf("possible recursion, eventCount=%d", eventCount)
	}
}

func TestEventErrorHandlerPanicNoRecursion(t *testing.T) {
	p := &fakeProvider{name: "f", errors: []error{errors.New("provider fail")}}
	var errEvents int
	e := newPanicEngine(t, p, func(ev core.Event) {
		if ev.Type == core.EventError {
			errEvents++
			panic("error-handler-panic")
		}
	})
	_, err := e.Run(context.Background(), "hi")
	if err == nil {
		t.Fatal("want error")
	}
	if errEvents != 1 {
		t.Fatalf("EventError emitted %d times, want 1 (no recursion)", errEvents)
	}
}

func TestEventToolStartedHandlerPanicRepairsTranscript(t *testing.T) {
	reg := tool.NewRegistry()
	if err := reg.Register(tool.NewRawTool("t", "", []byte(`{"type":"object"}`), func(context.Context, json.RawMessage) (string, error) {
		return "ok", nil
	})); err != nil {
		t.Fatal(err)
	}
	hist := inmemory.New()
	p := &fakeProvider{name: "f", responses: []*core.Response{
		{Message: core.Message{Role: core.RoleAssistant, ToolCalls: []core.ToolCall{{ID: "1", Name: "t", Args: []byte(`{}`)}}}},
	}}
	e, err := New(Deps{Provider: p, History: hist, Execution: execution.Autonomous(), MaxIterations: 5, Tools: reg, EventHandler: func(ev core.Event) {
		if ev.Type == core.EventToolStarted {
			panic("x")
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(context.Background(), "hi"); err == nil {
		t.Fatal("want error")
	}
	msgs, _ := hist.Messages(context.Background())
	assertValidTranscript(t, msgs)
}

func TestUTF8TruncationDoesNotSplitCodePoint(t *testing.T) {
	// multibyte content forced to truncate
	s := strings.Repeat("é", 100) + strings.Repeat("世界", 100)
	got := truncateUTF8(s, 5)
	if !utf8.ValidString(got) {
		t.Fatalf("truncated string invalid UTF-8: %q", got)
	}
	if len(got) > 5 {
		t.Fatalf("len=%d > 5", len(got))
	}
	// history truncation
	t2 := []core.Message{{Role: core.RoleUser, Content: strings.Repeat("世界", 100)}}
	truncateOldest(&t2)
	if !utf8.ValidString(t2[0].Content) {
		t.Fatalf("history truncation produced invalid UTF-8: %q", t2[0].Content)
	}
}
