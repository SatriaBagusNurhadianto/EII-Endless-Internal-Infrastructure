package inmemory

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/memory"
)

func TestRecallRanksByQueryThenRecency(t *testing.T) {
	m := New()
	ctx := context.Background()
	_ = m.Store(ctx, memory.Item{ID: "1", Content: "go pointers", CreatedAt: time.Now()})
	_ = m.Store(ctx, memory.Item{ID: "2", Content: "go interfaces", CreatedAt: time.Now().Add(time.Second)})
	_ = m.Store(ctx, memory.Item{ID: "3", Content: "cooking", CreatedAt: time.Now().Add(2 * time.Second)})

	got, err := m.Recall(ctx, "go", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "2" || got[1].ID != "1" {
		t.Fatalf("recall = %+v", got)
	}

	got, _ = m.Recall(ctx, "", 2)
	if len(got) != 2 || got[0].ID != "3" {
		t.Fatalf("recent recall = %+v", got)
	}
}

func TestStoreAndRecallCopyMetadata(t *testing.T) {
	m := New()
	ctx := context.Background()

	nested := map[string]any{
		"k":       "v",
		"list":    []any{"a", []any{"b", "c"}},
		"deep":    map[string]any{"x": []any{1.0, 2.0}},
		"bytes":   []byte("raw"),
		"raw":     json.RawMessage(`{"n":1}`),
		"strings": []string{"s1", "s2"},
		"sm":      map[string]string{"a": "b"},
	}
	in := memory.Item{ID: "1", Content: "x", Metadata: nested}
	_ = m.Store(ctx, in)

	// Caller mutates nested data after Store; stored state must be unaffected.
	nested["k"] = "mutated"
	nested["list"].([]any)[0] = "MUT"
	nested["list"].([]any)[1].([]any)[0] = "MUT"
	nested["deep"].(map[string]any)["x"].([]any)[0] = 99.0
	nested["bytes"].([]byte)[0] = 'X'
	nested["raw"].(json.RawMessage)[0] = 'X'
	nested["strings"].([]string)[0] = "MUT"
	nested["sm"].(map[string]string)["a"] = "MUT"

	got, _ := m.Recall(ctx, "x", 10)
	g := got[0].Metadata
	if g["k"] != "v" ||
		g["list"].([]any)[0] != "a" ||
		g["list"].([]any)[1].([]any)[0] != "b" ||
		g["deep"].(map[string]any)["x"].([]any)[0] != 1.0 ||
		string(g["bytes"].([]byte)) != "raw" ||
		string(g["raw"].(json.RawMessage)) != `{"n":1}` ||
		g["strings"].([]string)[0] != "s1" ||
		g["sm"].(map[string]string)["a"] != "b" {
		t.Fatalf("Store must deep-copy nested data, got %+v", g)
	}

	// Caller mutates nested data returned by Recall; stored state must be unaffected.
	g["k"] = "changed"
	g["list"].([]any)[0] = "MUT"
	g["list"].([]any)[1].([]any)[0] = "MUT"
	g["deep"].(map[string]any)["x"].([]any)[0] = 99.0
	g["bytes"].([]byte)[0] = 'X'
	g["raw"].(json.RawMessage)[0] = 'X'
	g["strings"].([]string)[0] = "MUT"
	g["sm"].(map[string]string)["a"] = "MUT"

	again, _ := m.Recall(ctx, "x", 10)
	a := again[0].Metadata
	if a["k"] != "v" ||
		a["list"].([]any)[0] != "a" ||
		a["list"].([]any)[1].([]any)[0] != "b" ||
		a["deep"].(map[string]any)["x"].([]any)[0] != 1.0 ||
		string(a["bytes"].([]byte)) != "raw" ||
		string(a["raw"].(json.RawMessage)) != `{"n":1}` ||
		a["strings"].([]string)[0] != "s1" ||
		a["sm"].(map[string]string)["a"] != "b" {
		t.Fatalf("Recall must return a deep copy, got %+v", a)
	}
}

func TestRecallCopiesItem(t *testing.T) {
	m := New()
	ctx := context.Background()
	_ = m.Store(ctx, memory.Item{ID: "1", Content: "x", Metadata: map[string]any{"k": "v"}})
	got, _ := m.Recall(ctx, "x", 10)
	got[0].ID = "mut"
	got[0].Content = "mut"
	got[0].Metadata["k"] = "mut"
	again, _ := m.Recall(ctx, "x", 10)
	if again[0].ID != "1" || again[0].Content != "x" || again[0].Metadata["k"] != "v" {
		t.Fatalf("Recall must return copies, got %+v", again[0])
	}
}
