package engine

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/tool"
)

func TestAssembleBuildsRequest(t *testing.T) {
	reg := tool.NewRegistry()
	noop := func(context.Context, json.RawMessage) (string, error) { return "", nil }
	if err := reg.Register(tool.NewRawTool("t", "d", json.RawMessage(`{"type":"object"}`), noop)); err != nil {
		t.Fatal(err)
	}
	req, truncated, err := assemble(assembleRequest{
		SystemPrompt: "you are helpful",
		Transcript:   []core.Message{{Role: core.RoleUser, Content: "hi"}},
		Tools:        reg,
		Budget:       0,
		Counter:      provider.HeuristicCounter{},
		ToolCalling:  true,
	})
	if err != nil || truncated {
		t.Fatalf("err=%v truncated=%v", err, truncated)
	}
	if req.Messages[0].Role != core.RoleSystem || req.Messages[0].Content != "you are helpful" {
		t.Fatalf("system message = %+v", req.Messages[0])
	}
	if len(req.Tools) != 1 {
		t.Fatalf("tools = %+v", req.Tools)
	}
}

func TestAssembleClampsAndTruncates(t *testing.T) {
	reg := tool.NewRegistry()
	noop := func(context.Context, json.RawMessage) (string, error) { return "", nil }
	if err := reg.Register(tool.NewRawTool("t", "d", json.RawMessage(`{"type":"object"}`), noop)); err != nil {
		t.Fatal(err)
	}
	long := make([]core.Message, 0, 100)
	for i := 0; i < 100; i++ {
		long = append(long, core.Message{Role: core.RoleUser, Content: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"})
	}
	req, truncated, err := assemble(assembleRequest{
		Transcript:  long,
		Tools:       reg,
		Budget:      50,
		Counter:     provider.HeuristicCounter{},
		ToolCalling: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !truncated {
		t.Fatal("expected truncation")
	}
	if got := (provider.HeuristicCounter{}).CountRequest(req); got > 50 {
		t.Fatalf("count = %d, want <= 50", got)
	}
	if len(req.Tools) != 0 {
		t.Fatal("ToolCalling=false must drop tools")
	}
}

func TestAssembleOverflowErrors(t *testing.T) {
	_, _, err := assemble(assembleRequest{
		SystemPrompt: string(make([]byte, 4096)),
		Budget:       8,
		Counter:      provider.HeuristicCounter{},
	})
	if err == nil {
		t.Fatal("err = nil, want ErrContextOverflow")
	}
}

func TestAssemblePreservesToolPairingWhenTruncating(t *testing.T) {
	reg := tool.NewRegistry()
	transcript := []core.Message{
		{Role: core.RoleUser, Content: "start"},
		{Role: core.RoleAssistant, ToolCalls: []core.ToolCall{{ID: "1", Name: "t"}}},
		{Role: core.RoleTool, Content: "result", ToolCallID: "1"},
		{Role: core.RoleAssistant, Content: "done"},
	}
	req, _, err := assemble(assembleRequest{Transcript: transcript, Budget: 8, Counter: provider.HeuristicCounter{}, Tools: reg})
	if err != nil {
		t.Fatal(err)
	}
	// no orphaned tool result without its assistant call
	for i, m := range req.Messages {
		if m.Role == core.RoleTool {
			if i == 0 {
				t.Fatal("orphan tool result at start")
			}
			prev := req.Messages[i-1]
			if prev.Role != core.RoleAssistant && prev.Role != core.RoleTool {
				t.Fatalf("tool result without preceding assistant call: %+v", req.Messages)
			}
		}
	}
}

func TestEffectiveBudget(t *testing.T) {
	if b, _ := effectiveBudget(0, 0, 100); b != 100 {
		t.Fatalf("unknown maxctx, user 100 -> %d", b)
	}
	if b, _ := effectiveBudget(10000, 1000, 0); b != 9000 {
		t.Fatalf("auto -> %d, want 9000", b)
	}
	if b, _ := effectiveBudget(10000, 1000, 99999); b != 9000 {
		t.Fatalf("clamp -> %d, want 9000", b)
	}
	if b, _ := effectiveBudget(10000, 1000, 100); b != 100 {
		t.Fatalf("user under limit -> %d, want 100", b)
	}
	if _, err := effectiveBudget(100, 4096, 0); err == nil {
		t.Fatal("reserve >= maxContext must overflow")
	}
}
