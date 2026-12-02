# EII MVP Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the EII MVP — a Go framework that runs an autonomous LLM agent loop with tool calling, streaming, conversation history, long-term memory, retry/fallback, and events.

**Architecture:** One Go module. A leaf `core` package holds shared types; domain packages (`provider`, `tool`, `history`, `memory`, `execution`) depend only on `core`; `internal/engine` holds the loop, provider chain, and context assembly; the root `eii` package is the facade. Built-in providers and stores are imported by the user, never by the framework.

**Tech Stack:** Go >= 1.22, standard library only.

**Spec:** `docs/superpowers/specs/2026-11-18-eii-mvp-design.md`

## Global Constraints

- Module path: `github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure`
  (confirmed).
- `go.mod` declares `go 1.22`.
- Zero external modules: `go.mod` has no `require` entries.
- Dependency rules (asserted by a test):
  - `core` imports stdlib only.
  - `provider`, `tool`, `history`, `memory`, `execution` import `core` + stdlib only.
  - `internal/engine` imports `core` + those domain packages only.
  - root `eii` does not import `provider/ollama`, `provider/openai`, `history/inmemory`, or `memory/inmemory`.
- Tests run with `go test ./... -race`; **total** coverage >= 80%, enforced by
  an executed gate `go run ./scripts/coverage-check` (exits 1 below 80%). Not
  per-package, to avoid shallow tests.
- `go vet ./...` clean.
- Every exported identifier has a doc comment.
- No placeholders, stubs, or `TODO` without a linked issue.
- Commit messages: `feat:`, `test:`, `refactor:`, `docs:`, `chore:` as appropriate.

## Review Focus

The spec implies these inputs; no task below would catch them by default. Each
is pinned by a test added to the owning task.

1. **Already-cancelled context at `Run` entry** — a caller passes a cancelled
   `ctx`; the expected behavior is `ctx.Err()` returned and no provider call.
   (Task 16)
2. **Nil event handler** — a caller does not set `WithEventHandler`; the run
   must proceed and events are dropped, not panicked on. (Task 12)
3. **Provider returns `(nil, nil)`** — a buggy provider returns no response and
   no error; the engine must surface an error, not dereference nil. (Task 11)
4. **Cancellation while waiting for the agent slot** — a second `Run` with a
   cancelled context must return `ctx.Err()` immediately, not wait. (Task 16)
5. **Unknown tool name from the model** — the model emits a call the registry
   does not know; the expected behavior is an error tool message fed back to the
   model, and the loop continues. (Task 12)

---

## File Structure

```
eii/
├── go.mod, Makefile, .gitignore
├── eii.go                 Agent, NewAgent, Run, Close
├── options.go             Config, Option, With*
├── aliases.go             type aliases
├── core/core.go           shared types + sentinel errors
├── provider/provider.go   Provider, Streamer, Counter, errors, IsRetryable
├── provider/stream.go     CompleteFromStream, HeuristicCounter
├── provider/ollama/ollama.go
├── provider/openai/openai.go
├── tool/schema.go         reflection JSON Schema builder
├── tool/tool.go           Tool, Registry, NewTool[T], NewRawTool
├── history/history.go
├── history/inmemory/inmemory.go
├── memory/memory.go
├── memory/inmemory/inmemory.go
├── execution/execution.go
├── internal/engine/assemble.go   context assembly + budget
├── internal/engine/call.go       provider chain + retry/fallback
├── internal/engine/engine.go     Engine, loop, events, abort
├── examples/simple/main.go
├── examples/ollama/main.go
├── scripts/coverage-check/main.go
├── docs/architecture.md
└── README.md
```

---

## Phase 0 — Scaffold

### Task 1: Module scaffold and git baseline

**Files:**
- Create: `go.mod`, `Makefile`, `.gitignore`

**Interfaces:**
- Consumes: nothing.
- Produces: a buildable module named `github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure`.

- [ ] **Step 1: Create `go.mod` with the confirmed module path**

Module path confirmed: `github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure`
(no Git remote exists; confirmed explicitly before `go.mod`).

```
module github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure

go 1.22
```

- [ ] **Step 2: Create the directory tree** from the File Structure above (empty dirs are fine; Go does not need files in them yet).

- [ ] **Step 3: Create `Makefile`**

```make
build:
	go build ./...
test:
	go test ./... -race
vet:
	go vet ./...
cover:
	go test ./... -cover
```

- [ ] **Step 4: Create `.gitignore`**

```
/out
*.test
*.out
```

- [ ] **Step 5: Verify the module builds and has no dependencies**

Run: `go build ./... && go mod tidy && cat go.mod`
Expected: build succeeds; `go.mod` still has no `require` block.

- [ ] **Step 6: Initialize git and make the baseline commit**

Run: `git init && git add -A && git commit -m "chore: scaffold EII module"`
Expected: commit created. If the directory is already a repository, skip `git init`.

---

## Phase 1 — Core kernel and domain packages

### Task 2: `core` types and sentinel errors

**Files:**
- Create: `core/core.go`
- Test: `core/core_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces: `Role`, `RoleSystem/RoleUser/RoleAssistant/RoleTool`, `Message`,
  `ToolCall`, `EventType`, `EventRunStarted/EventTextDelta/EventToolCall/
  EventToolStarted/EventToolResult/EventContextTruncated/EventRunCompleted/
  EventError`, `Event`, `Request`, `Response`, `Usage`, `Capabilities`,
  `ToolSpec`, `RunResult`, `LoopState`, `RetryPolicy`, `ErrStreamAborted`,
  `ErrRepeatedToolCall`, `ErrContextOverflow`, `ErrNoProvider`, `ErrAgentClosed`.

- [ ] **Step 1: Write the failing test**

```go
package core

import (
	"errors"
	"testing"
)

func TestEventTypeValuesAreStable(t *testing.T) {
	cases := map[EventType]string{
		EventRunStarted:       "run_started",
		EventTextDelta:        "text_delta",
		EventToolCall:         "tool_call",
		EventToolStarted:      "tool_started",
		EventToolResult:       "tool_result",
		EventContextTruncated: "context_truncated",
		EventRunCompleted:     "run_completed",
		EventError:            "error",
	}
	for got, want := range cases {
		if string(got) != want {
			t.Fatalf("event %v = %q, want %q", got, string(got), want)
		}
	}
}

func TestSentinelErrorsAreDistinct(t *testing.T) {
	all := []error{ErrStreamAborted, ErrRepeatedToolCall, ErrContextOverflow, ErrNoProvider, ErrAgentClosed}
	for i, a := range all {
		for j, b := range all {
			if i != j && errors.Is(a, b) {
				t.Fatalf("errors %d and %d must differ", i, j)
			}
		}
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./core/ -run 'TestEventTypeValuesAreStable|TestSentinelErrorsAreDistinct' -v`
Expected: FAIL — `core` has no types yet (compile error).

- [ ] **Step 3: Implement `core/core.go`** with exactly the types in spec §7.1.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./core/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add core/
git commit -m "feat: add core types and sentinel errors"
```

---

### Task 3: `provider` interfaces, error types, `IsRetryable`

**Files:**
- Create: `provider/provider.go`
- Test: `provider/provider_test.go`

**Interfaces:**
- Consumes: `core`.
- Produces: `Provider`, `Streamer`, `Counter`, `StatusError`, `TransportError`,
  `IsRetryable`.

- [ ] **Step 1: Write the failing test**

```go
package provider

import (
	"context"
	"errors"
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
)

func TestIsRetryable(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"transport", &TransportError{Provider: "p", Err: errors.New("boom")}, true},
		{"status 429", &StatusError{Provider: "p", StatusCode: 429}, true},
		{"status 500", &StatusError{Provider: "p", StatusCode: 500}, true},
		{"status 503", &StatusError{Provider: "p", StatusCode: 503}, true},
		{"status 400", &StatusError{Provider: "p", StatusCode: 400}, false},
		{"status 401", &StatusError{Provider: "p", StatusCode: 401}, false},
		{"canceled", context.Canceled, false},
		{"deadline", context.DeadlineExceeded, false},
		{"plain", errors.New("nope"), false},
	}
	for _, c := range cases {
		if got := IsRetryable(c.err); got != c.want {
			t.Errorf("%s: IsRetryable = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestStatusErrorUnwrap(t *testing.T) {
	base := errors.New("http")
	err := &StatusError{Provider: "ollama", StatusCode: 500, Err: base}
	if !errors.Is(err, base) {
		t.Fatal("StatusError must unwrap")
	}
	if err.Error() == "" {
		t.Fatal("Error() must not be empty")
	}
}

var _ Provider = (*fakeProvider)(nil)

type fakeProvider struct{}

func (fakeProvider) Name() string                        { return "fake" }
func (fakeProvider) Capabilities() core.Capabilities     { return core.Capabilities{} }
func (fakeProvider) Complete(context.Context, *core.Request) (*core.Response, error) {
	return &core.Response{}, nil
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./provider/ -run 'TestIsRetryable|TestStatusErrorUnwrap' -v`
Expected: FAIL (undefined symbols).

- [ ] **Step 3: Implement `provider/provider.go`** per spec §7.2: interfaces and error types. `IsRetryable` returns true for `*TransportError`, `*StatusError` with 429 or 5xx, and a `net.Error` that reports `Timeout()` or `Temporary()`; false for `context.Canceled`/`context.DeadlineExceeded` and everything else.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./provider/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add provider/provider.go provider/provider_test.go
git commit -m "feat: add provider interfaces and retry classification"
```

---

### Task 4: `CompleteFromStream` and `HeuristicCounter`

**Files:**
- Create: `provider/stream.go`
- Test: `provider/stream_test.go`

**Interfaces:**
- Consumes: `Streamer`, `Counter`, `core`.
- Produces: `CompleteFromStream(ctx, Streamer, *core.Request) (*core.Response, error)`,
  `HeuristicCounter` with `CountRequest(*core.Request) int`.

- [ ] **Step 1: Write the failing test**

```go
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
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./provider/ -run 'TestCompleteFromStream|TestHeuristicCounter' -v`
Expected: FAIL (undefined).

- [ ] **Step 3: Implement `provider/stream.go`** per spec §7.2. `CompleteFromStream`
  builds a `core.Message{Role: core.RoleAssistant, Content: strings.Builder}` and
  appends `ToolCalls`; it returns any error from the stream unchanged (a handler
  error therefore reaches the caller as-is).
  `HeuristicCounter.CountRequest` = `8 + Σ(4 + len(Content)/4)` per message +
  `Σ(4 + len(Args)/4)` per tool call + `Σ(8 + len(Parameters)/4)` per tool.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./provider/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add provider/stream.go provider/stream_test.go
git commit -m "feat: add CompleteFromStream and HeuristicCounter"
```

---

### Task 5: `history` and the in-memory store

**Files:**
- Create: `history/history.go`, `history/inmemory/inmemory.go`
- Test: `history/history_test.go`, `history/inmemory/inmemory_test.go`

**Interfaces:**
- Consumes: `core`.
- Produces: `history.History`, `inmemory.New() *Store`.

- [ ] **Step 1: Write the failing test**

```go
package inmemory

import (
	"context"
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
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./history/... -v`
Expected: FAIL.

- [ ] **Step 3: Implement** `history.History` and `inmemory.Store` (mutex-guarded
  slice). `Append` stores a deep copy; `Messages` returns a deep copy of each
  message, including the `ToolCalls` slice and every `Args` byte slice. A caller
  mutating any returned data must not affect the store.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./history/... -race -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add history/
git commit -m "feat: add history interface and in-memory store"
```

---

### Task 6: `memory` and the in-memory store

**Files:**
- Create: `memory/memory.go`, `memory/inmemory/inmemory.go`
- Test: `memory/memory_test.go`, `memory/inmemory/inmemory_test.go`

**Interfaces:**
- Consumes: `core` (nothing needed).
- Produces: `memory.Item`, `memory.Memory`, `inmemory.New() *Store`.

- [ ] **Step 1: Write the failing test**

```go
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
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./memory/... -v`
Expected: FAIL.

- [ ] **Step 3: Implement** `memory.Item`, `memory.Memory`, and `inmemory.Store`
  (query overlap on content/metadata, case-insensitive; then `CreatedAt`
  descending; empty query = recency only). `memory.Item.Metadata` is
  `map[string]any`. `Store` deep-copies the incoming `Item` and its `Metadata`;
  `Recall` returns recursively deep-copied items. A recursive `deepCopy`
  supports `nil`, `bool`, integer/float kinds, `string`, `[]any`, `[]string`,
  `map[string]any`, `map[string]string`, `[]byte`, `json.RawMessage`,
  `time.Time`; unknown types are passed through (immutability not guaranteed).
  Mutating anything passed to `Store` or returned from `Recall`, including
  nested data, never affects stored state.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./memory/... -race -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add memory/
git commit -m "feat: add memory interface and in-memory store"
```

---

### Task 7: `execution` strategies

**Files:**
- Create: `execution/execution.go`
- Test: `execution/execution_test.go`

**Interfaces:**
- Consumes: `core.LoopState`.
- Produces: `Execution`, `Autonomous() Execution`, `SingleTurn() Execution`.

- [ ] **Step 1: Write the failing test**

```go
package execution

import (
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
)

func TestAutonomous(t *testing.T) {
	e := Autonomous()
	cases := []struct {
		state core.LoopState
		want  bool
	}{
		{core.LoopState{Iterations: 1, MaxIterations: 10, LastToolCalls: 1}, true},
		{core.LoopState{Iterations: 10, MaxIterations: 10, LastToolCalls: 1}, false},
		{core.LoopState{Iterations: 1, MaxIterations: 10, LastToolCalls: 0}, false},
	}
	for _, c := range cases {
		if got := e.Continue(c.state); got != c.want {
			t.Errorf("%+v: Continue = %v, want %v", c.state, got, c.want)
		}
	}
}

func TestSingleTurn(t *testing.T) {
	if SingleTurn().Continue(core.LoopState{Iterations: 1, MaxIterations: 10, LastToolCalls: 1}) {
		t.Fatal("SingleTurn must never continue")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./execution/ -v`
Expected: FAIL.

- [ ] **Step 3: Implement** `Execution`, `Autonomous`, `SingleTurn`.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./execution/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add execution/
git commit -m "feat: add execution strategies"
```

---

### Task 8: Reflection JSON Schema builder

**Files:**
- Create: `tool/schema.go`
- Test: `tool/schema_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces: `buildSchema(t reflect.Type) (json.RawMessage, error)` (unexported),
  used by Task 9.

- [ ] **Step 1: Write the failing test**

```go
package tool

import (
	"encoding/json"
	"testing"
)

type inner struct {
	Code int `json:"code"`
}

type sample struct {
	Name    string   `json:"name" jsonschema:"description=the name;required"`
	Count   int      `json:"count"`
	Tags    []string `json:"tags"`
	Opt     *string  `json:"opt"`
	Nested  inner    `json:"nested"`
	Skipped string   `json:"-"`
}

func TestBuildSchemaShape(t *testing.T) {
	raw, err := buildSchema(reflectTypeOf[sample]())
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	props := doc["properties"].(map[string]any)
	if _, ok := props["skipped"]; ok {
		t.Fatal("json:\"-\" field must be omitted")
	}
	if _, ok := props["nested"]; !ok {
		t.Fatal("nested struct field must appear")
	}
	required := map[string]bool{}
	for _, r := range doc["required"].([]any) {
		required[r.(string)] = true
	}
	for _, want := range []string{"name", "count", "nested"} {
		if !required[want] {
			t.Errorf("required missing %q: %v", want, doc["required"])
		}
	}
	for _, notWant := range []string{"tags", "opt", "skipped"} {
		if required[notWant] {
			t.Errorf("%q must not be required", notWant)
		}
	}
	name := props["name"].(map[string]any)
	if name["description"] != "the name" {
		t.Fatalf("description = %v", name["description"])
	}
}

func TestBuildSchemaUnsupportedTypeErrors(t *testing.T) {
	type bad struct{ Ch chan int `json:"ch"` }
	if _, err := buildSchema(reflectTypeOf[bad]()); err == nil {
		t.Fatal("unsupported field type must return an error")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./tool/ -run TestBuildSchema -v`
Expected: FAIL.

- [ ] **Step 3: Implement `tool/schema.go`**: `buildSchema` supports struct,
  primitives, slices, nested structs, pointers; honors `json` name, `-`,
  `omitempty`, and `jsonschema:"description=...;optional|required"`; returns an
  error for unsupported types (chan, func, map with non-string keys). Add the
  helper `reflectTypeOf[T any]() reflect.Type` used above.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./tool/ -run TestBuildSchema -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add tool/schema.go tool/schema_test.go
git commit -m "feat: add reflection JSON Schema builder"
```

---

### Task 9: `Tool`, `Registry`, `NewTool[T]`, `NewRawTool`

**Files:**
- Create: `tool/tool.go`
- Test: `tool/tool_test.go`, `tool/registry_test.go`

**Interfaces:**
- Consumes: `buildSchema`, `core`.
- Produces: `Tool`, `NewTool[T]`, `NewRawTool`, `Registry`, `NewRegistry`,
  `ErrToolNotFound`, `ToolError`.

- [ ] **Step 1: Write the failing test**

```go
package tool

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
)

type readArgs struct {
	Path string `json:"path" jsonschema:"required"`
}

func TestNewToolTypedExecution(t *testing.T) {
	called := false
	tl := NewTool("read", "read a file", func(_ context.Context, a readArgs) (string, error) {
		called = true
		if a.Path != "a.txt" {
			t.Fatalf("path = %q", a.Path)
		}
		return "ok", nil
	})
	out, err := tl.Execute(context.Background(), json.RawMessage(`{"path":"a.txt"}`))
	if err != nil || out != "ok" || !called {
		t.Fatalf("out=%q err=%v called=%v", out, err, called)
	}
	if tl.Spec().Name != "read" {
		t.Fatalf("spec name = %q", tl.Spec().Name)
	}
}

func TestNewToolMissingRequiredArg(t *testing.T) {
	tl := NewTool("read", "read a file", func(_ context.Context, a readArgs) (string, error) {
		return "ok", nil
	})
	_, err := tl.Execute(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("missing required arg must error")
	}
}

func noopTool(name string) Tool {
	return NewRawTool(name, "", json.RawMessage(`{"type":"object"}`), func(context.Context, json.RawMessage) (string, error) {
		return "", nil
	})
}

func TestRegistryDuplicateAndPanic(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(noopTool("a")); err != nil {
		t.Fatalf("first Register: %v", err)
	}
	if err := r.Register(noopTool("a")); err == nil {
		t.Fatal("duplicate Register must error")
	}

	panicTool := NewRawTool("panic", "", json.RawMessage(`{"type":"object"}`), func(context.Context, json.RawMessage) (string, error) {
		panic("boom")
	})
	if err := r.Register(panicTool); err != nil {
		t.Fatalf("Register panic tool: %v", err)
	}

	_, err := r.Execute(context.Background(), core.ToolCall{Name: "panic"})
	var te *ToolError
	if !errors.As(err, &te) {
		t.Fatalf("panic must be recovered into ToolError, got %v", err)
	}
	if _, err := r.Execute(context.Background(), core.ToolCall{Name: "missing"}); !errors.Is(err, ErrToolNotFound) {
		t.Fatalf("unknown tool err = %v", err)
	}
}

func TestNewRegistryDuplicateFirstWins(t *testing.T) {
	first := NewRawTool("dup", "first", json.RawMessage(`{"type":"object"}`), func(context.Context, json.RawMessage) (string, error) {
		return "first", nil
	})
	second := NewRawTool("dup", "second", json.RawMessage(`{"type":"object"}`), func(context.Context, json.RawMessage) (string, error) {
		return "second", nil
	})
	r := NewRegistry(first, second)
	got, ok := r.Get("dup")
	if !ok {
		t.Fatal("dup not registered")
	}
	if got.Spec().Description != "first" {
		t.Fatalf("NewRegistry must keep the first duplicate, got %q", got.Spec().Description)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./tool/ -run 'TestNewTool|TestRegistry' -v`
Expected: FAIL.

- [ ] **Step 3: Implement `tool/tool.go`** per spec §7.3. `NewTool[T]` builds the
  schema via `buildSchema`, unmarshals args into `T`, validates required keys
  against the raw object, and calls `fn`. `Registry.Execute` holds the lock only
  for the lookup and recovers panics into `*ToolError`.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./tool/ -race -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add tool/tool.go tool/tool_test.go tool/registry_test.go
git commit -m "feat: add tool registry and typed tool constructors"
```

---

## Phase 2 — Internal engine

### Task 10: Context assembly and token budget

**Files:**
- Create: `internal/engine/assemble.go`
- Test: `internal/engine/assemble_test.go`

**Interfaces:**
- Consumes: `core`, `provider.Counter`, `tool.Registry`, `memory.Memory`.
- Produces: `assemble(req assembleRequest) (*core.Request, bool, error)` where
  `assembleRequest` has `SystemPrompt string`, `Transcript []core.Message`,
  `MemoryItems []memory.Item`, `Tools *tool.Registry`, `MaxContext int`,
  `MaxTokens int`, `Budget int`, `Counter provider.Counter`, `ToolCalling bool`;
  returns `(request, truncated, error)`. Also `effectiveBudget(maxContext,
  maxTokens, userBudget int) (int, error)`.

- [ ] **Step 1: Write the failing test**

```go
package engine

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/memory"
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
	if err != core.ErrContextOverflow {
		t.Fatalf("err = %v, want ErrContextOverflow", err)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/engine/ -run TestAssemble -v`
Expected: FAIL.

- [ ] **Step 3: Implement `internal/engine/assemble.go`** per spec §8.4:
  `effectiveBudget(maxContext, maxTokens, userBudget)` with `reserve = maxTokens
  or 4096`, `limit = maxContext - reserve`, `ErrContextOverflow` if `limit <= 0`
  when `maxContext > 0`, clamp `userBudget` to `limit`. Render memory as one
  `system` message. Truncate at exchange boundaries: drop oldest memory → drop
  oldest exchange → truncate oldest history message. **The system prompt is never
  dropped or truncated; tool specs are never dropped.** `ErrContextOverflow` if
  system prompt + tool specs alone exceed the budget. Drop tools when
  `ToolCalling` is false.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/engine/ -run TestAssemble -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/engine/assemble.go internal/engine/assemble_test.go
git commit -m "feat: add context assembly and token budget"
```

---

### Task 11: Provider chain, retry, fallback

**Files:**
- Create: `internal/engine/call.go`
- Test: `internal/engine/call_test.go`

**Interfaces:**
- Consumes: `provider.Provider`, `provider.Streamer`, `core`.
- Produces: `call(ctx, providers []provider.Provider, req *core.Request, retry core.RetryPolicy, emit func(core.Event)) (*core.Response, error)`;
  `sleep func(ctx context.Context, d time.Duration) bool` is a package var for testing.

- [ ] **Step 1: Write the failing test**

```go
package engine

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
)

type fakeProvider struct {
	name     string
	responses []*core.Response
	errors    []error
	events    int
	calls     int
}

func (f *fakeProvider) Name() string                    { return f.name }
func (f *fakeProvider) Capabilities() core.Capabilities { return core.Capabilities{Streaming: false} }
func (f *fakeProvider) Complete(context.Context, *core.Request) (*core.Response, error) {
	f.calls++
	i := f.calls - 1
	if i < len(f.errors) && f.errors[i] != nil {
		return nil, f.errors[i]
	}
	if i < len(f.responses) {
		return f.responses[i], nil
	}
	return &core.Response{}, nil
}

func TestCallRetriesThenSucceeds(t *testing.T) {
	f := &fakeProvider{errors: []error{&provider.TransportError{Err: errors.New("x")}}, responses: []*core.Response{{}}}
	got, err := call(context.Background(), []provider.Provider{f}, &core.Request{}, core.RetryPolicy{Attempts: 3, Backoff: time.Millisecond}, func(core.Event) {})
	if err != nil || got == nil {
		t.Fatalf("err=%v resp=%v", err, got)
	}
	if f.calls != 2 {
		t.Fatalf("calls = %d, want 2", f.calls)
	}
}

func TestCallFallsBackOnNonRetryable(t *testing.T) {
	a := &fakeProvider{errors: []error{&provider.StatusError{StatusCode: 400}}}
	b := &fakeProvider{responses: []*core.Response{{}}}
	_, err := call(context.Background(), []provider.Provider{a, b}, &core.Request{}, core.RetryPolicy{Attempts: 2, Backoff: time.Millisecond}, func(core.Event) {})
	if err != nil {
		t.Fatal(err)
	}
	if a.calls != 1 || b.calls != 1 {
		t.Fatalf("a=%d b=%d", a.calls, b.calls)
	}
}

// streamingProvider implements provider.Provider + provider.Streamer.
type streamingProvider struct {
	name      string
	events    []core.Event
	streamErr error
	calls     int
}

func (s *streamingProvider) Name() string                    { return s.name }
func (s *streamingProvider) Capabilities() core.Capabilities { return core.Capabilities{Streaming: true} }
func (s *streamingProvider) Complete(ctx context.Context, req *core.Request) (*core.Response, error) {
	return provider.CompleteFromStream(ctx, s, req)
}
func (s *streamingProvider) Stream(ctx context.Context, _ *core.Request, handle func(core.Event) error) error {
	s.calls++
	for _, ev := range s.events {
		if err := handle(ev); err != nil {
			return err
		}
	}
	return s.streamErr
}

func TestCallDoesNotRetryAfterPartialOutput(t *testing.T) {
	a := &streamingProvider{name: "a", events: []core.Event{{Type: core.EventTextDelta, Text: "x"}}, streamErr: errors.New("mid-stream")}
	b := &fakeProvider{name: "b", responses: []*core.Response{{}}}

	var seen int
	_, err := call(context.Background(), []provider.Provider{a, b}, &core.Request{}, core.RetryPolicy{Attempts: 3, Backoff: time.Millisecond}, func(core.Event) { seen++ })
	if err == nil {
		t.Fatal("mid-stream error must propagate")
	}
	if a.calls != 1 {
		t.Fatalf("streaming provider called %d times, want 1 (no retry after partial output)", a.calls)
	}
	if b.calls != 0 {
		t.Fatalf("fallback provider called %d times, want 0 (no fallback after partial output)", b.calls)
	}
	if seen == 0 {
		t.Fatal("consumer must have received at least one event before the error")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/engine/ -run TestCall -v`
Expected: FAIL.

- [ ] **Step 3: Implement `internal/engine/call.go`** per spec §8.2. Track
  `eventsEmitted`; never retry `core.ErrStreamAborted`, `ctx.Err()`, or after
  `eventsEmitted > 0`; only `provider.IsRetryable`; sleep via the `sleep` var
  (return false on `ctx.Done()`); backoff `min(30s, Backoff * 2^(attempt-1))`
  with ±10% jitter.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/engine/ -run TestCall -v`
Expected: PASS.

- [ ] **Step 5: Add the Review Focus 3 test**

```go
func TestCallNilResponseIsError(t *testing.T) {
	f := &fakeProvider{responses: []*core.Response{nil}}
	if _, err := call(context.Background(), []provider.Provider{f}, &core.Request{}, core.RetryPolicy{Attempts: 1}, func(core.Event) {}); err == nil {
		t.Fatal("(nil, nil) from a provider must surface as an error")
	}
}
```

Run: `go test ./internal/engine/ -run TestCallNilResponseIsError -v`
Expected: PASS after Step 3 makes `call` reject a nil response.

- [ ] **Step 6: Commit**

```bash
git add internal/engine/call.go internal/engine/call_test.go
git commit -m "feat: add provider chain with bounded retry and fallback"
```

---

### Task 12: Engine loop, events, abort repair

**Files:**
- Create: `internal/engine/engine.go`, `internal/engine/loop.go`
- Test: `internal/engine/engine_test.go`

**Interfaces:**
- Consumes: `assemble`, `call`, `history.History`, `memory.Memory`,
  `tool.Registry`, `execution.Execution`, `provider.Provider`.
- Produces: `Deps`, `Engine`, `New(Deps) (*Engine, error)`,
  `(*Engine).Run(ctx, input string) (*core.RunResult, error)`,
  `(*Engine).Close() error`.

- [ ] **Step 1: Write the failing test** — happy path

Reuses `fakeProvider` defined in Task 11 (same `engine` test package).

```go
package engine

import (
	"context"
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/execution"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/history/inmemory"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/tool"
)

func newTestEngine(t *testing.T, p provider.Provider, tl tool.Tool) *Engine {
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
		Execution:     execution.Autonomous(),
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
	e := newTestEngine(t, p, nil)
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
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/engine/ -run TestEngineStopsWhenNoToolCalls -v`
Expected: FAIL.

- [ ] **Step 3: Implement `engine.go` and `loop.go`** per spec §8.1: write-through
  history, event order, repeated-batch guard, execute every call once, tool
  errors fed back, `Stopped`, `abort` repair, top-level recover, nil-handler safe.

- [ ] **Step 4: Add and run the loop behavior tests**

Cover: model stops without tool calls (`Stopped == false`); `SingleTurn` with a
tool call (`Stopped == true`, transcript valid); iteration cap; repeated batch →
`ErrRepeatedToolCall` + repair; tool error fed back; cancel → repair + `ctx.Err()`;
panic in handler recovered; two identical calls in one batch both execute;
unknown tool name fed back.

Run: `go test ./internal/engine/ -race -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/engine/engine.go internal/engine/loop.go internal/engine/engine_test.go
git commit -m "feat: add agent loop with events and abort repair"
```

---

## Phase 3 — Built-in providers

### Task 13: Ollama provider

**Files:**
- Create: `provider/ollama/ollama.go`
- Test: `provider/ollama/ollama_test.go`

**Interfaces:**
- Consumes: `provider`, `core`.
- Produces: `New(opts ...Option) (*Provider, error)`, `WithModel`, `WithBaseURL`,
  `WithHTTPClient`, `WithStreaming`, `Provider` (implements `provider.Provider`
  and `provider.Streamer`).

- [ ] **Step 1: Write the failing test** with `httptest`:
  request body shape (`model`, `messages`, `tools`, `stream`); non-streaming
  response parse; streaming NDJSON parse (deltas + multiple tool calls); non-2xx
  → `*provider.StatusError`; connection failure → `*provider.TransportError`.

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./provider/ollama/ -v`
Expected: FAIL.

- [ ] **Step 3: Implement `provider/ollama/ollama.go`** per spec §7.2. `New`
  requires a model (`WithModel`) and defaults `WithBaseURL` to
  `http://localhost:11434`; `Name() == "ollama"`; `Complete` POSTs `/api/chat`
  with `stream:false`; `Stream` POSTs with `stream:true` and parses NDJSON;
  wrap transport errors in `provider.TransportError`, non-2xx in
  `provider.StatusError`.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./provider/ollama/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add provider/ollama/
git commit -m "feat: add Ollama provider"
```

---

### Task 14: OpenAI-compatible provider

**Files:**
- Create: `provider/openai/openai.go`
- Test: `provider/openai/openai_test.go`

**Interfaces:**
- Consumes: `provider`, `core`.
- Produces: `New(opts ...Option) (*Provider, error)`, `WithModel`, `WithBaseURL`,
  `WithAPIKey`, `WithHTTPClient`, `WithStreaming`.

- [ ] **Step 1: Write the failing test** with `httptest`: request shape including
  `Authorization: Bearer`; non-streaming parse; SSE parse across split writes,
  multiple tool calls by index, `[DONE]`, blank lines; error mapping.

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./provider/openai/ -v`
Expected: FAIL.

- [ ] **Step 3: Implement `provider/openai/openai.go`** per spec §7.2. `New`
  requires model and base URL; `Complete` POSTs `/chat/completions` with
  `stream:false`; `Stream` POSTs with `stream:true` and parses SSE, reassembling
  tool-call arguments by index; `Name() == "openai-compatible"`.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./provider/openai/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add provider/openai/
git commit -m "feat: add OpenAI-compatible provider"
```

---

## Phase 4 — Facade

### Task 15: `Config`, options, defaults

**Files:**
- Create: `options.go`
- Test: `options_test.go`

**Interfaces:**
- Consumes: all domain packages, `core`.
- Produces: `Config`, `Option`, all `With*` functions, `defaultConfig() Config`.

- [ ] **Step 1: Write the failing test** — defaults applied; each option mutates
  the right field; validation errors (`WithProvider(nil)`, `WithMaxIterations(0)`,
  `WithRetry(0, 0)`, `WithContextBudget(-1)`); `NewAgent` without provider →
  `core.ErrNoProvider`.

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test . -run 'TestConfig|TestOptions|TestNewAgent' -v`
Expected: FAIL.

- [ ] **Step 3: Implement `options.go`** per spec §7.7 with the defaults table.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test . -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add options.go options_test.go
git commit -m "feat: add facade options and defaults"
```

---

### Task 16: `Agent`

**Files:**
- Create: `eii.go`
- Test: `eii_test.go`

**Interfaces:**
- Consumes: `engine`, `options`.
- Produces: `Agent`, `NewAgent(opts ...Option) (*Agent, error)`,
  `(*Agent).Run(ctx, input string) (*core.RunResult, error)`,
  `(*Agent).Close() error`.

**Lifecycle and concurrency contract (`Agent.Close` + `Run`):**

One **admission/linearization point**, guarded by `mu`. A `Run` is *admitted*
at the instant it holds the size-1 semaphore **and**, while holding `mu`,
observes `closed == false`. `Close` linearizes by setting `closed = true`
under `mu`. `mu` protects only `closed`; it is never held across `engine.Run`.
`Close` never needs `mu` while a `Run` holds `sem`. Because both the admission
check and `closed = true` happen under `mu`, exactly one order results; there
is no unsynchronized read.

- **Admission vs Close:** a `Run` whose admission commits *before* `Close`'s
  `closed = true` is admitted and may proceed; `Close` does not cancel it. A
  `Run` not yet admitted when `closed == true` is observed returns
  `core.ErrAgentClosed`.
- **`Run` already waiting on `sem` when `Close` occurs:** it is not yet
  admitted. When it later acquires `sem`, it re-checks `closed` under `mu`; if
  `closed`, it releases `sem` and returns `core.ErrAgentClosed`. (If the active
  `Run` releases `sem` concurrently, the `mu` order decides; only an admission
  committed before `closed = true` proceeds.) A blocked `Run` whose `ctx` is
  cancelled returns `ctx.Err()` instead.
- **Close idempotent + concurrency-safe:** `sync.Once`; exactly one caller
  performs shutdown; concurrent/repeated `Close` are safe.
- `Close()` **returns immediately**; does **not** wait for an in-flight `Run`;
  does **not** cancel it.
- **`engine.Close()` does not release or invalidate anything a `Run` needs.**
  In MVP it is a **no-op** that does not nil `provider`, `history`, `memory`,
  `tools`, or per-run state; an active `Run` continues. (Releasing shared
  resources would require refcounting active runs; deferred.)
- **`Close() error`:** first call returns `engine.Close()`'s error (nil in
  MVP); `sync.Once` stores it; repeated and concurrent calls return the same
  recorded result and do **not** re-call `engine.Close`. Repeated `Close` is a
  no-op, not an error; `Close` never returns `core.ErrAgentClosed`.
- **`Run` admission order:** check `ctx.Err()` first (pre-cancelled →
  `ctx.Err()`, no admission, no provider call, no side effects); then a fast
  `closed` check; then `select` acquire `sem` (or `ctx.Done()`); then re-check
  `closed` under `mu`, commit admission, `defer` release `sem`. The deferred
  semaphore release always runs.

- [ ] **Step 1: Write the failing test** — minimal agent runs; concurrent `Run`
  serializes; cancelled second `Run` returns `ctx.Err()` without running; a
  pre-cancelled `ctx` returns `ctx.Err()`, makes no provider call, and has no
  side effects; a `Run` waiting on `sem` when `Close` occurs is rejected with
  `core.ErrAgentClosed` after acquiring `sem`; after `Close`, `Run` returns
  `core.ErrAgentClosed`; concurrent `Close` calls are safe; `Close` called
  during an active `Run` returns immediately without cancelling it; `Close` is
  repeated-call no-op returning the same result and never `ErrAgentClosed`;
  admission-then-`Close` ordering (a `Run` admitted before `Close` proceeds).

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test . -run TestAgent -v`
Expected: FAIL.

- [ ] **Step 3: Implement `eii.go`** per spec §7.7: `NewAgent` builds `Config`,
  applies defaults, builds `engine.Deps`, calls `engine.New`. `Run` admission
  order: check `ctx.Err()`; fast `closed` check under `mu`; `select` acquire
  `sem` or `ctx.Done()`; re-check `closed` under `mu` and release `sem` if
  closed; commit admission; `defer` release `sem`. `Close` under `sync.Once`:
  set `closed=true` under `mu`, call `engine.Close` once, store result; return
  stored result on repeated/concurrent calls; `engine.Close` is a no-op that
  does not invalidate provider/history/memory/tools; does not cancel an active
  `Run`.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test . -race -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add eii.go eii_test.go
git commit -m "feat: add Agent facade"
```

---

### Task 17: Aliases

**Files:**
- Create: `aliases.go`
- Test: `aliases_test.go`

**Interfaces:**
- Consumes: all packages.
- Produces: type aliases for the public domain types.

- [ ] **Step 1: Write the failing test**

```go
package eii

import (
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
)

func TestAliasesAreIdentical(t *testing.T) {
	var p provider.Provider
	var q Provider = p
	_ = q
	var m Message = core.Message{}
	_ = m
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test . -run TestAliases -v`
Expected: FAIL.

- [ ] **Step 3: Implement `aliases.go`** per spec §7.8.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test . -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add aliases.go aliases_test.go
git commit -m "feat: add facade type aliases"
```

---

## Phase 5 — Examples, docs, hardening

### Task 18: Offline example

**Files:**
- Create: `examples/simple/main.go`

**Interfaces:**
- Consumes: `eii`, `provider`, `tool`, `history/inmemory`.
- Produces: an executable example.

- [ ] **Step 1: Write `examples/simple/main.go`** with a scripted fake provider
  defined in the example, one tool, and an event handler that prints deltas.

- [ ] **Step 2: Verify it runs offline**

Run: `go run ./examples/simple`
Expected: prints the fake assistant output and exits 0.

- [ ] **Step 3: Commit**

```bash
git add examples/simple/
git commit -m "docs: add offline example"
```

---

### Task 19: Ollama example

**Files:**
- Create: `examples/ollama/main.go`

**Interfaces:**
- Consumes: `eii`, `provider/ollama`.
- Produces: an executable example that skips without env.

- [ ] **Step 1: Write `examples/ollama/main.go`** reading `OLLAMA_BASE_URL` and
  `OLLAMA_MODEL`, printing a clear skip message when absent.

- [ ] **Step 2: Verify it skips cleanly**

Run: `go run ./examples/ollama`
Expected: prints the skip message, exits 0.

- [ ] **Step 3: Commit**

```bash
git add examples/ollama/
git commit -m "docs: add Ollama example"
```

---

### Task 20: README and architecture doc

**Files:**
- Create: `README.md`, `docs/architecture.md`

**Interfaces:**
- Consumes: the finished code.
- Produces: documentation.

- [ ] **Step 1: Write `README.md`** — install, minimal example, tool example,
  streaming events, defaults table, next steps.

- [ ] **Step 2: Write `docs/architecture.md`** — layers, dependency rules
  (spec §5), loop (spec §8.1), retry rules (spec §8.2), event contract (spec §8.5).

- [ ] **Step 3: Verify every code sample compiles**

Run: `go build ./...`
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add README.md docs/architecture.md
git commit -m "docs: add README and architecture guide"
```

---

### Task 21: Dependency-boundary test and hardening

**Files:**
- Create: `internal/engine/boundary_test.go`
- Create: `scripts/coverage-check/main.go`
- Test: `internal/engine/boundary_test.go`

**Interfaces:**
- Consumes: `go list`.
- Produces: a test that enforces spec §5.

- [ ] **Step 1: Write the failing test** — run `go list -deps -json ./...` (or
  `go list -f '{{.ImportPath}} {{join .Imports " "}}' ./...`), parse, and assert:
  `core` imports only stdlib; domain packages import only `core` + stdlib;
  `internal/engine` imports only `core` + domain; root `eii` does not import
  `provider/ollama`, `provider/openai`, `history/inmemory`, `memory/inmemory`.

- [ ] **Step 2: Run the test to verify it passes** (it should pass once all
  packages exist).

Run: `go test ./internal/engine/ -run TestDependencyBoundaries -v`
Expected: PASS.

- [ ] **Step 3: Run the full suite with race**

Run: `go test ./... -race -count=1`
Expected: PASS.

- [ ] **Step 4: Verify minimum coverage (>= 80%) — executed acceptance gate**

A small cross-platform Go program enforces the gate (no shell-only tooling, no
external dependency). Create `scripts/coverage-check/main.go` (stdlib only):

```go
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

func main() {
	out, err := exec.Command("go", "test", "./...", "-count=1", "-coverprofile=cover.out").CombinedOutput()
	if err != nil {
		fmt.Fprintln(os.Stderr, string(out))
		os.Exit(1)
	}
	funcs, err := exec.Command("go", "tool", "cover", "-func=cover.out").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, string(funcs))
		os.Exit(1)
	}
	lines := strings.Split(strings.TrimSpace(string(funcs)), "\n")
	last := strings.Fields(lines[len(lines)-1]) // total: (statements) NN.N%
	if len(last) < 3 {
		fmt.Fprintln(os.Stderr, "could not parse total coverage:", last)
		os.Exit(1)
	}
	pct, err := strconv.ParseFloat(strings.TrimSuffix(last[len(last)-1], "%"), 64)
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not parse total coverage:", last)
		os.Exit(1)
	}
	fmt.Printf("total coverage: %.1f%%\n", pct)
	if pct < 80.0 {
		fmt.Fprintf(os.Stderr, "coverage %.1f%% < 80%%\n", pct)
		os.Exit(1)
	}
}
```

- [ ] **Step 4a: Run `go test` with `-coverprofile`**

Run: `go test ./... -count=1 -coverprofile=cover.out`
Expected: tests pass; `cover.out` written.

- [ ] **Step 4b: Run the enforced gate; process must fail below 80%**

Run: `go run ./scripts/coverage-check`
Expected: prints `total coverage: NN.N%` with `NN.N >= 80.0` and **exits 0**.
Expected on regression: `coverage NN.N% < 80%` on stderr and **exits 1**.

The gate uses **total** coverage, not per-package. Per-package 80% is *not*
forced, to avoid shallow tests that only inflate percentages. Coverage must
reflect behavior pinned by each task's tests. Do not lower the bar, add shallow
tests, skip tests, or strip assertions to make it pass.

- [ ] **Step 5: Commit**

```bash
git add internal/engine/boundary_test.go scripts/coverage-check/main.go
git commit -m "test: enforce dependency boundaries and coverage gate"
```

---

## Self-Review

**Spec coverage:** every spec section maps to a task — §5/§6 → Task 1 + 21;
§7.1 → Task 2; §7.2 → Tasks 3–4; §7.3 → Tasks 8–9; §7.4 → Task 5; §7.5 →
Task 6; §7.6 → Task 7; §7.7 → Tasks 15–16; §7.8 → Task 17; §8.1 → Task 12;
§8.2 → Task 11; §8.3 → Task 9; §8.4 → Task 10; §8.5 → Task 12; §10 → Tasks
9–17; §11 → Tasks 18–20; §12 → the phase order.

**Step scan:** each step is one action with a checkable result; code blocks are
limited to test assertions and signatures.

**Type consistency:** `buildSchema`, `reflectTypeOf`, `CountRequest`,
`CompleteFromStream`, `assemble`, `effectiveBudget`, `call`, `Deps`,
`NewRegistry`, `NewRawTool`, `NewTool[T]`, `RunResult.Stopped`,
`EventToolStarted`, `core.ErrStreamAborted`, `core.ErrContextOverflow`,
`core.ErrNoProvider`, `core.ErrRepeatedToolCall`, `core.ErrAgentClosed` are used
with the same names and signatures as the spec.

**Review Focus:** items 1, 2, 4, 5 → Task 16 and Task 12 tests; item 3 → Task 11
test.

**Proportion:** the plan is longer than the spec because it carries exact test
assertions and signatures; the implementation bodies are left to the executor.


---

## Phase 2 targeted revision (applied)

- **Event handler panic propagation:** e.emit recovers handler panics -> error; no _ = e.emit swallowing; all events propagate; provider streaming stops on callback error; callback error not retried; transcript repaired; EventError/EventRunCompleted handler panics recovered + returned; no recursive emission.
- **EventError semantics:** once, terminal only; not retryable attempts, not tool-result errors, not handler errors.
- **Per-provider request assembly:** call uildReq(p) uses p.Capabilities() (ToolCalling, MaxContext); incompatible providers skipped.
- **Retry attempts:** Attempts total per provider incl first; worst Attempts x providers.
- **UTF-8 truncation:** 	runcateUTF8; no split code points; system prompt + tool specs safe; exchange pairing preserved.
- **Streaming Usage:** core.Event.Usage *core.Usage + EventUsage; captured if reported; unknown != zero.
- call signature: emit func(core.Event) error, uildReq func(provider.Provider)(*core.Request,error).


- core.Response.Usage, core.Event.Usage, core.RunResult.Usage are *core.Usage. nil=unknown; non-nil zero=known-zero; non-nil=known. Run aggregates RunResult.Usage only if every relevant provider response reports usage.
