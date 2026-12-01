package inmemory

import (
	"context"
	"sync"
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
)

func TestAppendAndMessagesRoundTrip(t *testing.T) {
	h := New()
	ctx := context.Background()
	_ = h.Append(ctx, core.Message{Role: core.RoleUser, Content: "a"})
	_ = h.Append(ctx, core.Message{Role: core.RoleAssistant, Content: "b"})
	got, err := h.Messages(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Content != "a" || got[1].Content != "b" {
		t.Fatalf("messages = %+v", got)
	}
}

func TestMessagesReturnsCopy(t *testing.T) {
	h := New()
	ctx := context.Background()
	_ = h.Append(ctx, core.Message{Role: core.RoleUser, Content: "a"})
	got, _ := h.Messages(ctx)
	got[0].Content = "mutated"
	again, _ := h.Messages(ctx)
	if again[0].Content != "a" {
		t.Fatal("Messages must return a copy")
	}
}

func TestMessagesDeepCopiesNestedData(t *testing.T) {
	h := New()
	ctx := context.Background()
	_ = h.Append(ctx, core.Message{
		Role:      core.RoleAssistant,
		Content:   "answer",
		ToolCalls: []core.ToolCall{{ID: "1", Name: "read", Args: []byte(`{"path":"a"}`)}},
	})
	got, _ := h.Messages(ctx)
	got[0].Content = "mutated"
	got[0].ToolCalls[0].Name = "mutated"
	got[0].ToolCalls[0].Args[0] = 'X'
	got[0].ToolCalls = append(got[0].ToolCalls, core.ToolCall{ID: "2"})

	again, _ := h.Messages(ctx)
	if again[0].Content != "answer" ||
		again[0].ToolCalls[0].Name != "read" ||
		string(again[0].ToolCalls[0].Args) != `{"path":"a"}` ||
		len(again[0].ToolCalls) != 1 {
		t.Fatalf("nested data was shared: %+v", again[0])
	}
}

func TestAppendCopiesInput(t *testing.T) {
	h := New()
	ctx := context.Background()
	args := []byte(`{"a":1}`)
	calls := []core.ToolCall{{ID: "1", Name: "n", Args: args}}
	_ = h.Append(ctx, core.Message{Role: core.RoleAssistant, ToolCalls: calls})
	calls[0].Name = "mut"
	args[0] = 'X'

	got, _ := h.Messages(ctx)
	if got[0].ToolCalls[0].Name != "n" || string(got[0].ToolCalls[0].Args) != `{"a":1}` {
		t.Fatalf("Append must copy input: %+v", got[0].ToolCalls[0])
	}
}

func TestConcurrentAccess(t *testing.T) {
	h := New()
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); _ = h.Append(ctx, core.Message{Role: core.RoleUser, Content: "x"}) }()
		go func() { defer wg.Done(); _, _ = h.Messages(ctx) }()
	}
	wg.Wait()
}
