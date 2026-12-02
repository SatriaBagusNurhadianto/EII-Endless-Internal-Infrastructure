package engine

import (
	"context"
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/memory"
)

func TestMemHistoryAndCloseAndRenderMemory(t *testing.T) {
	h := newMemHistory()
	ctx := context.Background()
	_ = h.Append(ctx, core.Message{Role: core.RoleUser, Content: "x", ToolCalls: []core.ToolCall{{ID: "1", Args: []byte(`{}`)}}})
	got, _ := h.Messages(ctx)
	if len(got) != 1 || got[0].Content != "x" {
		t.Fatalf("memHistory=%+v", got)
	}
	got[0].Content = "mut"
	got[0].ToolCalls[0].Args[0] = 'X'
	again, _ := h.Messages(ctx)
	if again[0].Content != "x" || string(again[0].ToolCalls[0].Args) != `{}` {
		t.Fatalf("memHistory deep copy=%+v", again[0])
	}

	e, _ := New(Deps{Provider: &nilProvider{}})
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}

	// renderMemory via assemble with memory items
	_, _, err := assemble(assembleRequest{SystemPrompt: "s", MemoryItems: []memory.Item{{Content: "remember this"}, {Content: "and this"}}})
	if err != nil {
		t.Fatal(err)
	}
}

type nilProvider struct{}

func (nilProvider) Name() string                    { return "nil" }
func (nilProvider) Capabilities() core.Capabilities { return core.Capabilities{} }
func (nilProvider) Complete(context.Context, *core.Request) (*core.Response, error) {
	return &core.Response{}, nil
}
