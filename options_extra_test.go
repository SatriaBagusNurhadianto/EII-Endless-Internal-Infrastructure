package eii

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/tool"
	historyinmemory "github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/history/inmemory"
	memoryinmemory "github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/memory/inmemory"
)

func TestOptionsWithToolsHistoryMemoryCounter(t *testing.T) {
	noop := func(context.Context, json.RawMessage) (string, error) { return "", nil }
	a, err := NewAgent(
		WithProvider(&fakeProvider{name: "f"}),
		WithTools(tool.NewRawTool("t", "", json.RawMessage(`{"type":"object"}`), noop)),
		WithHistory(historyinmemory.New()),
		WithMemory(memoryinmemory.New()),
		WithCounter(provider.HeuristicCounter{}),
	)
	if err != nil {
		t.Fatal(err)
	}
	_ = a
}
