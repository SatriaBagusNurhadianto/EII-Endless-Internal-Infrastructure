package engine

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/execution"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/history/inmemory"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/tool"
)

func newTestEngine(t *testing.T, p provider.Provider, tl tool.Tool, exec execution.Execution) *Engine {
	t.Helper()
	reg := tool.NewRegistry()
	if tl != nil {
		if err := reg.Register(tl); err != nil {
			t.Fatal(err)
		}
	}
	e, err := New(Deps{
		Provider:      p,
		History:       inmemory.New(),
		Execution:     exec,
		MaxIterations: 5,
		Tools:         reg,
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestEngineStopsWhenNoToolCalls(t *testing.T) {
	p := &fakeProvider{name: "f", responses: []*core.Response{
		{Message: core.Message{Role: core.RoleAssistant, Content: "done"}},
	}}
	e := newTestEngine(t, p, nil, execution.Autonomous())
	res, err := e.Run(context.Background(), "hi")
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "done" {
		t.Fatalf("text=%q, want %q", res.Text, "done")
	}
	if res.Stopped {
		t.Fatal("model finishing without tool calls is not a strategy stop")
	}
}

func TestSingleTurnWithToolCallKeepsTranscriptValid(t *testing.T) {
	reg := tool.NewRegistry()
	if err := reg.Register(tool.NewRawTool("t", "", []byte(`{"type":"object"}`), func(context.Context, json.RawMessage) (string, error) {
		return "ok", nil
	})); err != nil {
		t.Fatal(err)
	}
	hist := inmemory.New()
	p := &fakeProvider{name: "f", responses: []*core.Response{
		{Message: core.Message{Role: core.RoleAssistant, ToolCalls: []core.ToolCall{{ID: "1", Name: "t", Args: []byte(`{}`)}}}},
		{Message: core.Message{Role: core.RoleAssistant, Content: "after"}},
	}}
	e, err := New(Deps{Provider: p, History: hist, Execution: execution.SingleTurn(), MaxIterations: 5, Tools: reg})
	if err != nil {
		t.Fatal(err)
	}
	res, err := e.Run(context.Background(), "hi")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Stopped {
		t.Fatal("SingleTurn with a tool call -> Stopped=true")
	}
	msgs, _ := hist.Messages(context.Background())
	assertValidTranscript(t, msgs)
	if p.calls != 1 {
		t.Fatalf("SingleTurn must not make a second provider call, calls=%d", p.calls)
	}
}

func TestUnknownToolNameFedBack(t *testing.T) {
	hist := inmemory.New()
	p := &fakeProvider{name: "f", responses: []*core.Response{
		{Message: core.Message{Role: core.RoleAssistant, ToolCalls: []core.ToolCall{{ID: "1", Name: "nope", Args: []byte(`{}`)}}}},
		{Message: core.Message{Role: core.RoleAssistant, Content: "ok"}},
	}, caps: core.Capabilities{ToolCalling: true}}
	e, err := New(Deps{Provider: p, History: hist, Execution: execution.Autonomous(), MaxIterations: 5, Tools: tool.NewRegistry()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(context.Background(), "hi"); err != nil {
		t.Fatal(err)
	}
	msgs, _ := hist.Messages(context.Background())
	found := false
	for _, m := range msgs {
		if m.Role == core.RoleTool && m.ToolCallID == "1" {
			found = true
			if !strings.Contains(m.Content, "ERROR") {
				t.Fatalf("unknown tool must feed an error back, got %q", m.Content)
			}
		}
	}
	if !found {
		t.Fatal("no tool result message for unknown tool")
	}
	assertValidTranscript(t, msgs)
}

func assertValidTranscript(t *testing.T, msgs []core.Message) {
	t.Helper()
	answered := map[string]bool{}
	for _, m := range msgs {
		if m.Role == core.RoleAssistant {
			for _, c := range m.ToolCalls {
				answered[c.ID] = false
			}
		}
		if m.Role == core.RoleTool {
			answered[m.ToolCallID] = true
		}
	}
	for id, ok := range answered {
		if !ok {
			t.Fatalf("tool call %s has no result; transcript invalid", id)
		}
	}
}
