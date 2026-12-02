package engine

import (
	"context"
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/execution"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/history/inmemory"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/tool"
)

func usageEngine(t *testing.T, responses []*core.Response) *Engine {
	t.Helper()
	p := &fakeProvider{name: "f", responses: responses, caps: core.Capabilities{ToolCalling: true}}
	e, err := New(Deps{Provider: p, History: inmemory.New(), Execution: execution.Autonomous(), MaxIterations: 5, Tools: tool.NewRegistry()})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestRunUsageSingleNonzero(t *testing.T) {
	e := usageEngine(t, []*core.Response{{Message: core.Message{Role: core.RoleAssistant, Content: "x"}, Usage: &core.Usage{PromptTokens: 1, CompletionTokens: 2, TotalTokens: 3}}})
	res, err := e.Run(context.Background(), "hi")
	if err != nil {
		t.Fatal(err)
	}
	if res.Usage == nil || res.Usage.TotalTokens != 3 {
		t.Fatalf("usage=%+v", res.Usage)
	}
}

func TestRunUsageSingleZero(t *testing.T) {
	e := usageEngine(t, []*core.Response{{Message: core.Message{Role: core.RoleAssistant, Content: "x"}, Usage: &core.Usage{PromptTokens: 0, CompletionTokens: 0, TotalTokens: 0}}})
	res, err := e.Run(context.Background(), "hi")
	if err != nil {
		t.Fatal(err)
	}
	if res.Usage == nil || res.Usage.TotalTokens != 0 {
		t.Fatalf("known zero total must be non-nil zero, usage=%+v", res.Usage)
	}
}

func TestRunUsageSingleUnknown(t *testing.T) {
	e := usageEngine(t, []*core.Response{{Message: core.Message{Role: core.RoleAssistant, Content: "x"}, Usage: nil}})
	res, err := e.Run(context.Background(), "hi")
	if err != nil {
		t.Fatal(err)
	}
	if res.Usage != nil {
		t.Fatalf("unknown must not become known-zero, usage=%+v", res.Usage)
	}
}

func TestRunUsageMultipleAllPresentAggregated(t *testing.T) {
	e := usageEngine(t, []*core.Response{
		{Message: core.Message{Role: core.RoleAssistant, ToolCalls: []core.ToolCall{{ID: "1", Name: "t"}}}, Usage: &core.Usage{PromptTokens: 1, CompletionTokens: 1, TotalTokens: 2}},
		{Message: core.Message{Role: core.RoleAssistant, Content: "done"}, Usage: &core.Usage{PromptTokens: 2, CompletionTokens: 3, TotalTokens: 5}},
	})
	res, err := e.Run(context.Background(), "hi")
	if err != nil {
		t.Fatal(err)
	}
	if res.Usage == nil || res.Usage.TotalTokens != 7 || res.Usage.PromptTokens != 3 || res.Usage.CompletionTokens != 4 {
		t.Fatalf("aggregated usage=%+v", res.Usage)
	}
}

func TestRunUsageMultipleOneUnknownNotComplete(t *testing.T) {
	e := usageEngine(t, []*core.Response{
		{Message: core.Message{Role: core.RoleAssistant, ToolCalls: []core.ToolCall{{ID: "1", Name: "t"}}}, Usage: &core.Usage{PromptTokens: 1, CompletionTokens: 1, TotalTokens: 2}},
		{Message: core.Message{Role: core.RoleAssistant, Content: "done"}, Usage: nil},
	})
	res, err := e.Run(context.Background(), "hi")
	if err != nil {
		t.Fatal(err)
	}
	if res.Usage != nil {
		t.Fatalf("partial aggregate must not be reported as complete total, usage=%+v", res.Usage)
	}
}
