# EII — Endless Internal Infrastructure (MVP Design)

- Date: 2026-11-18
- Status: draft, revised after independent review
- Language: Go (>= 1.22)
- Module path: `github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure`

---

## 1. Intent

EII is a Go framework that owns the internal infrastructure of an AI agent
harness: the execution loop, provider communication, tool dispatch, context
assembly, conversation history, long-term memory, retry/fallback, lifecycle,
and event reporting. A developer configures an agent (provider, tools, history,
memory, execution strategy) and calls `Run`. They do not rebuild the engine.

The framework is **agent-agnostic**. It ships mechanisms, not policies:
fallback, retry, budgeting, guards, hooks, and dispatch are mechanisms; "which
provider for which task" and "which tool is dangerous" are application policy,
supplied through options and extensions.

`Arfan-Local-Harness` (a working JS harness) is used only as a reference
implementation and case study. Nothing from Arfan is a dependency, and no Arfan
architecture is ported directly.

## 2. Goals, non-goals, anti-goals

### Goals (MVP)
- A working autonomous agent loop with tool calling, streaming, cancellation,
  and graceful shutdown.
- Provider abstraction with two real built-ins: Ollama and OpenAI-compatible.
- A typed tool system that does not require external schema dependencies.
- Separate, explicit abstractions for conversation history and long-term memory.
- Sane defaults; no boilerplate for a basic agent.
- Clean dependency boundaries and no external dependencies.
- Unit + integration tests, examples, and architecture docs.

### Non-goals (explicitly deferred)
Scheduling, multi-agent orchestration, observability backends, storage
backends, approval service, middleware pipeline, structured output, context
compaction, built-in Arfan-style tools, plugin system, and a public engine API.

### Anti-goals (would make this a failure even if it works)
- A pile of interfaces the developer must assemble themselves.
- Forcing developers to implement the execution engine.
- Exposing internal complexity as mandatory configuration.
- Locking developers into one agent strategy.
- A monolith that is hard to extend.
- Trading usability for abstraction nobody asked for.
- Trading extensibility for an API that is too small to build on.

## 3. Constraints

- Idiomatic Go; standard library first; zero external dependencies in MVP.
- Clean layered architecture; dependency direction is enforced and documented.
- Concurrency-safe, context-cancellation-aware, graceful shutdown.
- Backward compatibility for the public API once v1 ships.
- The public API stays small; internal flexibility must not inflate it.

## 4. Approaches considered

| Approach | Shape | Verdict |
|---|---|---|
| **A** | One Go module, layered packages, shared `core` kernel, internal engine, root facade | **Chosen.** Clean boundaries, independent built-ins, small public surface. Cost: a ~25-line alias layer. |
| B | One root package holding types + loop, generic helpers in `internal/` | Rejected: the API/engine boundary exists only by file, not by package. |
| C | Multi-module workspace (`eii/core`, `eii/providers/...`) | Rejected: versioning and DX friction are premature before v1. |
| D | Plugin/registry event-bus architecture | Rejected: over-abstraction and a monolith risk, against the stated constraints. |

A `core` package is required for a hard reason: interfaces need shared domain
types (`Message`, `Request`, `Event`), while `Config` needs the interfaces. If
both lived in one package, the import graph would cycle. `core` is the leaf that
breaks it.

## 5. Architecture overview

```
              ┌──────────────────────────┐
              │   eii  (facade publik)   │
              │  Agent, NewAgent, Option │
              └────────────┬─────────────┘
                           │
        ┌──────────────────┼──────────────────┐
        │                  │                  │
   ┌────▼────┐       ┌─────▼─────┐      ┌─────▼─────┐
   │ engine  │       │ providers │      │  memory   │
   │(internal)│      │ ollama/   │      │  + impl   │
   └────┬────┘       │ openai/   │      └─────┬─────┘
        │            └─────┬─────┘            │
        └──────────────────┼──────────────────┘
                           │
                    ┌──────▼──────┐
                    │    core     │  leaf: shared types + domain interfaces
                    └─────────────┘
```

Dependency rules (enforced by package placement and by `go list -deps` tests):

1. `core` imports only the standard library.
2. `provider`, `tool`, `history`, `memory`, `execution` import only `core` +
   stdlib.
3. `internal/engine` imports `core` and the four domain packages, nothing else.
4. Root `eii` imports `core`, the domain packages, and `internal/engine`.
5. **Root `eii` does not import any built-in implementation.** Built-ins are
   imported by the *user* (like `database/sql` drivers), which keeps the core
   module free of optional code and keeps the boundary testable.
6. Built-in implementations (`provider/ollama`, `provider/openai`,
   `history/inmemory`, `memory/inmemory`) import only their parent domain
   package, `core`, and stdlib.
7. Zero external modules.

## 6. Package structure

```
eii/
├── go.mod
├── eii.go                 package eii: Agent, NewAgent, Run, Close
├── options.go             Option, Config, With* functions
├── aliases.go             type aliases core.*/domain.* -> eii.*
├── core/
│   └── core.go            Message, Role, ToolCall, Event, EventType, Request,
│                          Response, Usage, Capabilities, ToolSpec, RunResult,
│                          LoopState, RetryPolicy, errors
├── provider/
│   ├── provider.go        Provider, Streamer, Counter, StatusError,
│   │                      TransportError, IsRetryable, CompleteFromStream,
│   │                      HeuristicCounter
│   ├── ollama/            package ollama
│   └── openai/            package openai (OpenAI-compatible)
├── tool/
│   ├── tool.go            Tool, Registry, NewTool[T], NewRawTool
│   └── schema.go          reflection JSON Schema builder (bounded)
├── history/
│   ├── history.go         History
│   └── inmemory/          package inmemory
├── memory/
│   ├── memory.go          Memory, Item
│   └── inmemory/          package inmemory
├── execution/
│   └── execution.go       Execution, Autonomous, SingleTurn
├── internal/
│   └── engine/            loop, provider chain, retry, dispatch, context assembly
├── examples/simple/       offline-runnable example
├── docs/architecture.md
└── README.md
```

## 7. Public API

### 7.1 `core` — shared kernel

```go
package core

type Role string
const (
    RoleSystem    Role = "system"
    RoleUser      Role = "user"
    RoleAssistant Role = "assistant"
    RoleTool      Role = "tool"
)

type Message struct {
    Role       Role
    Content    string
    ToolCalls  []ToolCall
    ToolCallID string
    Name       string
}

type ToolCall struct {
    ID   string
    Name string
    Args json.RawMessage
}

type EventType string
const (
    EventRunStarted        EventType = "run_started"
    EventTextDelta         EventType = "text_delta"
    EventToolCall          EventType = "tool_call"     // model produced a call (provider path)
    EventToolStarted       EventType = "tool_started"  // engine began executing (engine path)
    EventToolResult        EventType = "tool_result"   // engine finished executing (engine path)
    EventContextTruncated  EventType = "context_truncated"
    EventRunCompleted      EventType = "run_completed"
    EventError             EventType = "error"
    EventUsage             EventType = "usage"
)

// Event is a single struct on purpose: one type, a Type switch, no interface
// assertions at the call site. ToolCall and Message are nil unless the event
// carries them.
type Event struct {
    Type     EventType
    Text     string
    ToolCall *ToolCall
    Message  *Message
    Err      error
    Provider string
    Usage    *Usage // set when a streaming provider reports usage
}

type Request struct {
    Messages  []Message
    Tools     []ToolSpec
    Model     string
    MaxTokens int
}

type Response struct {
    Message Message
    Usage   *Usage // nil = unavailable; non-nil zero = reported zero
}

type Usage struct {
    PromptTokens     int
    CompletionTokens int
    TotalTokens      int
}

type Capabilities struct {
    Streaming   bool
    ToolCalling bool
    MaxContext  int // 0 = unknown
}

type ToolSpec struct {
    Name        string
    Description string
    Parameters  json.RawMessage // JSON Schema
}

type RunResult struct {
    Text       string
    Messages   []Message // only messages produced by this run (see §8.1)
    Usage      *Usage // nil = total unknown; non-nil zero = known zero total
    Iterations int
    Truncated  bool
    // Stopped is true when the loop ended because Execution.Continue returned
    // false (strategy) or the iteration cap was reached — not because the model
    // finished without tool calls. Tool calls are always executed first, so a
    // stopped run still has a complete transcript.
    Stopped bool
}

type LoopState struct {
    Iterations    int
    MaxIterations int
    LastToolCalls int
}

// RetryPolicy.Attempts is the total number of tries per provider, including
// the first attempt.
type RetryPolicy struct {
    Attempts int           // default 3
    Backoff  time.Duration // base backoff; default 200ms, exponential, capped
}

var (
    // ErrStreamAborted marks an error raised by the consumer's event handler
    // to stop a stream. The engine never retries or falls back on it.
    ErrStreamAborted   = errors.New("eii: stream aborted by consumer")
    ErrRepeatedToolCall = errors.New("eii: repeated identical tool-call batch")
    ErrContextOverflow  = errors.New("eii: request exceeds context budget")
    ErrNoProvider       = errors.New("eii: no provider configured")
    ErrAgentClosed      = errors.New("eii: agent is closed")
)
```

### 7.2 `provider`

```go
package provider

type Provider interface {
    Name() string
    Capabilities() core.Capabilities
    Complete(ctx context.Context, req *core.Request) (*core.Response, error)
}

// Streamer is optional. A provider that can stream implements it; the engine
// uses it when Capabilities.Streaming is true and the assertion succeeds.
// Callback form is deliberate: errors return directly, cancellation is the
// context, and no goroutine is created (nothing to leak). Returning an error
// from handle aborts the stream and is returned by Stream unchanged.
type Streamer interface {
    Stream(ctx context.Context, req *core.Request, handle func(core.Event) error) error
}

// Counter accounts for a whole request: message content, tool-call arguments,
// tool specifications, and provider formatting overhead. A provider with its
// own tokenizer implements it; the engine uses it for budget enforcement.
// Counting only free text is not enough — a request also pays for role markers,
// JSON structure, and the provider's chat template.
type Counter interface {
    CountRequest(req *core.Request) int
}

// StatusError carries an HTTP status so retry decisions are explicit.
type StatusError struct {
    Provider   string
    StatusCode int
    Err        error
}
func (e *StatusError) Error() string
func (e *StatusError) Unwrap() error

// TransportError wraps a network/transport failure. Providers must wrap
// transport errors so retry decisions are not string matching.
type TransportError struct {
    Provider string
    Err      error
}
func (e *TransportError) Error() string
func (e *TransportError) Unwrap() error

// IsRetryable reports whether err is safe to retry: transport errors, 429,
// and 5xx. It also sniffs net.Error for unwrapped errors. It returns false for
// context cancellation/deadline and for 4xx other than 429.
func IsRetryable(err error) bool

// CompleteFromStream lets a streaming-only provider satisfy Provider.
func CompleteFromStream(ctx context.Context, s Streamer, req *core.Request) (*core.Response, error)

// HeuristicCounter is the default. It counts bytes/4 for message content and
// tool-call arguments, and adds fixed structural overhead: 8 tokens base,
// 4 per message, 4 per tool call, 8 per tool spec. Approximate, documented.
type HeuristicCounter struct{}
func (HeuristicCounter) CountRequest(req *core.Request) int
```

Contract for streaming providers: emit `core.EventTextDelta` for text as it
arrives and one `core.EventToolCall` per **complete** tool call (arguments fully
parsed — partial JSON is unexecutable). `CompleteFromStream` aggregates text
and tool calls into one `core.Response`.

`Complete` is **mandatory for every provider**; `Streamer` is optional. This
keeps one interface and a simple engine. Streaming-only providers are fully
supported: implement `Stream`, and define `Complete` as

```go
func (p *Provider) Complete(ctx context.Context, req *core.Request) (*core.Response, error) {
    return provider.CompleteFromStream(ctx, p, req)
}
```

`Complete` must never return an "unsupported" error. A provider that can only
do non-streaming requests simply implements `Complete` and leaves
`Capabilities.Streaming = false`.

**Built-in constructors** (imported by the user, not by root):

```go
// package ollama
func New(opts ...Option) (*Provider, error)
func WithModel(string) Option          // required
func WithBaseURL(string) Option        // default http://localhost:11434
func WithHTTPClient(*http.Client) Option
func WithStreaming(bool) Option        // default true

// package openai
func New(opts ...Option) (*Provider, error)
func WithModel(string) Option          // required
func WithBaseURL(string) Option        // required
func WithAPIKey(string) Option
func WithHTTPClient(*http.Client) Option
func WithStreaming(bool) Option        // default true
```

Model ownership: each provider is constructed with its own model. The engine
sets `Request.Model` from `Config.Model` when that is non-empty (a global
override); otherwise the provider uses the model it was constructed with. This
is what makes a heterogeneous fallback chain (Ollama model name + OpenAI model
name) work.

### 7.3 `tool`

```go
package tool

type Tool interface {
    Spec() core.ToolSpec
    Execute(ctx context.Context, args json.RawMessage) (string, error)
}

// NewTool builds a Tool from a typed Go function. T may be any JSON-marshalable
// struct; the JSON Schema is derived from T with reflection (see §9.6).
func NewTool[T any](name, description string, fn func(context.Context, T) (string, error)) Tool

// NewRawTool is the escape hatch for schemas the reflection builder does not
// cover (unions, custom validators, external schema documents).
func NewRawTool(name, description string, params json.RawMessage,
    fn func(context.Context, json.RawMessage) (string, error)) Tool

type Registry struct { /* sync.RWMutex-guarded */ }
func NewRegistry(tools ...Tool) *Registry // duplicate names: first wins
func (r *Registry) Register(t Tool) error // duplicate name -> error
func (r *Registry) Get(name string) (Tool, bool)
func (r *Registry) Specs() []core.ToolSpec
func (r *Registry) Execute(ctx context.Context, call core.ToolCall) (string, error)
```

`Execute` returns `ErrToolNotFound` for unknown tools and wraps tool errors in
`ToolError` (with the tool name). Tool results longer than `Config.MaxToolResult`
are truncated before being appended to the transcript.

### 7.4 `history` — conversation transcript

```go
package history

type History interface {
    Append(ctx context.Context, msg core.Message) error
    Messages(ctx context.Context) ([]core.Message, error) // returns a copy
}
```
`history/inmemory` is the default. History is sequential and append-only; it is
the source of truth for the prompt transcript. The engine reads it at the start
of each `Run` and appends every message during the run (write-through), so a
partial run is always inspectable.

### 7.5 `memory` — long-term memory

```go
package memory

type Item struct {
    ID        string
    Content   string
    Metadata  map[string]any // JSON-compatible values; recursively deep-copied
    CreatedAt time.Time
}

type Memory interface {
    Store(ctx context.Context, item Item) error
    Recall(ctx context.Context, query string, limit int) ([]Item, error)
}
```
`memory/inmemory` ranks by query overlap then recency. The engine **only reads**
memory (`Recall`) when assembling context. Writing is application-driven: the
developer calls `Store` on their own instance. EII does not decide what is worth
remembering.

**Immutability.** `Store` and `Recall` return/store a recursive copy. `Metadata`
values are restricted to JSON-compatible types (`nil`, `bool`, numbers, `string`,
`[]any`, `map[string]any`, `[]string`, `map[string]string`, `[]byte`,
`json.RawMessage`, `time.Time`); nested maps and slices are copied recursively,
and `[]byte`/`json.RawMessage` are copied. Unsupported types are passed through
and immutability is not guaranteed for them. Mutating anything passed to `Store`
or returned from `Recall`, including nested data, never affects stored state.

### 7.6 `execution`

```go
package execution

type Execution interface {
    // Continue is called after a tool round has been executed. It reports
    // whether the engine should make another provider call. Pending tool calls
    // are always executed first, so a strategy can never leave the transcript
    // with an unanswered tool call.
    Continue(state core.LoopState) bool
}
func Autonomous() Execution // continue while tool calls remain and under the cap
func SingleTurn() Execution // at most one iteration: one provider call plus its tool round
```
The cap lives in `core.LoopState.MaxIterations`, set from `WithMaxIterations`.

### 7.7 Facade and options (`eii`)

```go
package eii

type Config struct {
    Provider      provider.Provider
    Fallbacks     []provider.Provider
    Model         string // optional global override; otherwise provider's own
    MaxTokens     int
    SystemPrompt  string
    Tools         []tool.Tool
    History       history.History
    Memory        memory.Memory
    MemoryLimit   int
    MaxToolResult int
    Execution     execution.Execution
    MaxIterations int
    ContextBudget int // tokens; 0 = derive from provider MaxContext
    Counter       provider.Counter
    Retry         core.RetryPolicy
    ToolTimeout   time.Duration // 0 = no timeout (context only)
    EventHandler  func(core.Event)
}

type Option func(*Config) error

func WithProvider(p provider.Provider, fallback ...provider.Provider) Option
func WithModel(string) Option
func WithMaxTokens(int) Option
func WithSystemPrompt(string) Option
func WithTools(...tool.Tool) Option
func WithHistory(history.History) Option
func WithMemory(memory.Memory) Option
func WithMemoryLimit(int) Option
func WithMaxToolResult(int) Option
func WithExecution(execution.Execution) Option
func WithMaxIterations(int) Option
func WithContextBudget(tokens int) Option
func WithCounter(provider.Counter) Option
func WithRetry(attempts int, backoff time.Duration) Option
func WithToolTimeout(time.Duration) Option
func WithEventHandler(func(core.Event)) Option

type Agent struct { /* owns *engine.Engine */ }
func NewAgent(opts ...Option) (*Agent, error)
func (a *Agent) Run(ctx context.Context, input string) (*core.RunResult, error)
func (a *Agent) Close() error
```

Defaults applied by `NewAgent`:

| Setting | Default |
|---|---|
| History | `history/inmemory` |
| Memory | none (context simply has no memory section) |
| MemoryLimit | 5 |
| MaxToolResult | 100 000 characters |
| Execution | `execution.Autonomous()` |
| MaxIterations | 10 |
| ContextBudget | 0 (derive from provider `MaxContext`) |
| Counter | `provider.HeuristicCounter` (whole-request accounting, approximate) |
| Retry | 3 attempts, 200ms base exponential backoff (capped at 30s, ±10% jitter) |
| ToolTimeout | 0 (context only) |
| Provider | **required** — `NewAgent` returns `core.ErrNoProvider` if none is set |

`Agent` serializes `Run` calls: one run at a time, so the event handler is never
called concurrently. The slot is acquired with a context-aware select, so a
cancelled caller does not wait behind a running agent:

```go
select {
case a.sem <- struct{}{}:
    defer func() { <-a.sem }()
case <-ctx.Done():
    return nil, ctx.Err()
}
```

**`Close` contract / admission linearization:**

One **admission/linearization point**, guarded by `mu`. A `Run` is *admitted*
at the instant it holds the size-1 semaphore **and**, while holding `mu`,
observes `closed == false`. `Close` linearizes by setting `closed = true`
under `mu`. `mu` protects only `closed`; it is never held across `engine.Run`.
Because both the admission check and `closed = true` happen under `mu`, exactly
one order results; there is no unsynchronized read. `Close` never needs `mu`
while a `Run` holds `sem`.

- **Admission vs Close:** a `Run` whose admission commits *before* `closed =
  true` is admitted and may proceed; `Close` does not cancel it. A `Run` not
  yet admitted when `closed == true` is observed returns `core.ErrAgentClosed`.
- **`Run` already waiting on `sem` when `Close` occurs:** it is not yet
  admitted. When it later acquires `sem`, it re-checks `closed` under `mu`; if
  `closed`, it releases `sem` and returns `core.ErrAgentClosed`. (If the active
  `Run` releases `sem` concurrently with `Close`, the `mu` order decides; only
  an admission committed before `closed = true` proceeds.) A blocked `Run`
  whose `ctx` is cancelled returns `ctx.Err()` instead.
- **Close idempotent + concurrency-safe:** `sync.Once`; exactly one caller
  performs shutdown; concurrent/repeated `Close` are safe.
- `Close()` returns immediately; it does **not** wait for an in-flight `Run`
  and does **not** cancel it.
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

### 7.8 Aliases

`eii` re-exports the domain types so the common path needs one import:
`Message`, `Event`, `Provider`, `Streamer`, `Tool`, `History`, `Memory`,
`Execution`, `RunResult`, `Item`, `RetryPolicy`, etc. (type aliases, so
`eii.Provider` and `provider.Provider` are identical).

## 8. Internal engine

### 8.1 Loop

```go
package engine

type Deps struct {
    Provider      provider.Provider
    Fallbacks     []provider.Provider
    History       history.History
    Memory        memory.Memory
    MemoryLimit   int
    MaxToolResult int
    Tools         *tool.Registry
    Execution     execution.Execution
    MaxIterations int
    SystemPrompt  string
    Model         string
    MaxTokens     int
    ContextBudget int
    Counter       provider.Counter
    Retry         core.RetryPolicy
    ToolTimeout   time.Duration
    EventHandler  func(core.Event)
}

func New(deps Deps) (*Engine, error)
func (e *Engine) Run(ctx context.Context, input string) (*core.RunResult, error)
func (e *Engine) Close() error
```

`Run` (writes through to `History`; `runMessages` collects only this run's
messages):

```
1. transcript = History.Messages(ctx)      // copy
   runMessages = []
   user = Message{Role: user, Content: input}
   append user to transcript, runMessages, History
   emit RunStarted
2. loop:
   a. if ctx.Err() != nil -> abort(ctx.Err())
   b. state.Iterations++
   c. req = assemble(system, transcript, memory, tools, budget, counter)
      - if truncated: emit EventContextTruncated; result.Truncated = true
      - if provider.Capabilities().ToolCalling == false: req.Tools = nil
   d. resp = call(ctx, req)                 // retry + fallback, §8.2
   e. append resp.Message to transcript, runMessages, History
   f. if len(resp.Message.ToolCalls) == 0 -> finish(stopped = false)
   g. sig = batchSignature(resp.Message.ToolCalls)   // ordered (name, canonical args)
      if sig in seenBatches -> abort(ErrRepeatedToolCall)
      seenBatches.add(sig)
   h. state.LastToolCalls = len(calls)
   i. for each call, in order, exactly once (no dedupe):
        emit EventToolStarted{ToolCall: call}
        out, err = Registry.Execute(ctx, call)   // ToolTimeout applied
        if err != nil:
            out = "ERROR: " + err.Error()        // fed back to the model
        append tool message to transcript, runMessages, History
        emit EventToolResult{ToolCall: call, Text: out, Err: err}
   j. if !Execution.Continue(state) -> finish(stopped = true)
3. finish(s): if s { result.Stopped = true }; emit RunCompleted
4. return RunResult{Text: lastAssistantText, Messages: runMessages, ...}
```

**Ordering rationale.** Tool calls are executed *before* `Continue` is asked.
A strategy that stops the loop therefore cannot leave a tool call without a
result — the transcript is always provider-valid, and a stopped run is reported
honestly through `RunResult.Stopped` rather than as a full autonomous finish.

**No in-batch deduplication.** Every tool call in a batch runs exactly once, in
order, even if two calls have identical names and arguments. Two identical calls
are not assumed to be a mistake, and silently dropping one could hide work the
model intended. The repeated-batch guard in step g still prevents a loop from
repeating the same batch across iterations.

**Tool errors do not abort the run.** They are appended to the transcript as
tool messages whose content is `ERROR: ...`, so the model can see the failure and
self-correct. This is the standard harness behavior and matches the reference
implementation. A panic inside a tool is recovered by `Registry.Execute` and
treated the same way.

**Abort / repair.** Any failure or cancellation mid-loop calls `abort(reason)`
before returning:

```
for each tool call in the last assistant message that has no matching tool
    result in transcript:
        append Message{Role: tool, Content: "ERROR: run aborted: " + reason,
                       ToolCallID: call.ID, Name: call.Name} to transcript + History
return nil, reason
```

This guarantees the persisted transcript is always provider-valid (no tool call
without a result). `Run` returns `(nil, err)` on failure; partial state is read
from `History`, not from a partial `RunResult`.

**Repeated batch** is compared against **all** batches earlier in the run, not
just the previous one. The signature is the ordered list of `(name, canonical
args)`; tool-call IDs are excluded. Canonical args = `json.Compact` of the raw
arguments.

### 8.2 Provider chain, retry, fallback — explicit limits

`call(ctx, req)`:

```
for each provider in [Provider, Fallbacks...]:
    for attempt := 1; attempt <= Retry.Attempts; attempt++:
        resp, eventsEmitted, err := complete(ctx, provider, req)
        if err == nil -> return resp
        if errors.Is(err, core.ErrStreamAborted) -> return err   // consumer abort
        if ctx.Err() != nil -> return err                        // never retry cancellation
        if eventsEmitted > 0 -> return err                       // never retry after partial output
        if !provider.IsRetryable(err) -> break                   // 4xx: next provider
        sleep(min(cap, backoff * 2^(attempt-1)) with ±10% jitter) or return on ctx.Done()
return lastErr
```

Rules, all load-bearing:

1. **Only LLM completion is retried.** Tool execution is never retried by the
   engine; tools are not assumed idempotent.
2. **No retry after partial output.** Once a provider has emitted any event for
   an attempt, that attempt is committed; a mid-stream failure propagates.
3. **Consumer aborts are never retried or fallen back on.** A handler error
   stops the run immediately.
4. **Retryable errors only.** Transport errors, 429, 5xx.
5. **Cancellation is never retried.**
6. **Bounded.** Worst case is `Attempts × (1 + len(Fallbacks))` LLM calls per
   loop turn. Backoff is capped at 30s with jitter to avoid thundering herds and
   integer overflow. `Attempts` is **total tries per provider, including the
   first**. On a provider's exhausted attempts (or a non-retryable error), the
   chain moves to the next provider; a non-retryable error on the last provider
   returns it.
7. **Per-provider request assembly.** Request assembly (tool inclusion and
   context truncation) is done per provider candidate using that provider's
   `Capabilities.ToolCalling` and `Capabilities.MaxContext`. A provider that
   cannot accept the request (e.g. context overflow) is skipped; tools are not
   sent to a provider that does not support tool calling, and a provider
   without tool-calling support is not used for a transcript containing tool
   interactions (assistant tool calls / tool results). The transcript is never
   silently transformed.
8. Streaming is preferred when available; otherwise `Complete` is used.

### 8.3 Tool dispatch

`Registry.Execute` recovers panics from tool code and returns them as
`ToolError`, so a buggy tool fails that tool call (and is fed back to the model)
instead of crashing the process. Unknown tools return `ErrToolNotFound`. The
registry lock is held only for the map lookup, never across `Execute`. Panics
escaping from user code are additionally contained by a top-level recover in
`Engine.Run`.

### 8.4 Context assembly and token budget

The assembler builds a `core.Request`:

- `req.Messages` = [system prompt] + [recalled-memory message, if any] + transcript
- `req.Tools` = the tool registry's specs
- `req.Model`, `req.MaxTokens` from config

Recalled memory uses `Recall(ctx, input, MemoryLimit)` and is rendered as one
`system`-role message so the counter sees it.

Effective budget:

```
reserve = Config.MaxTokens if > 0 else 4096
limit   = MaxContext - reserve          // only when MaxContext > 0, else 0
if MaxContext > 0 and limit <= 0: return ErrContextOverflow
budget = Config.ContextBudget
if budget <= 0 or (limit > 0 and budget > limit): budget = limit   // clamp
if budget > 0: enforce budget
```

Counting uses `Counter.CountRequest(req)`, so the whole request is accounted for:
message content, tool-call arguments, tool specifications, and structural
overhead. `HeuristicCounter` (bytes/4 plus fixed overhead: 8 base, 4 per
message, 4 per tool call, 8 per tool spec) is the default and is documented as
approximate. A provider with its own tokenizer implements `Counter` for exact
counts. Tool specs are counted and never dropped.

Truncation happens at **exchange boundaries** so tool-call/tool-result pairing
is never broken. An exchange is one assistant message that has tool calls plus
all tool messages that follow it, up to the next assistant message.

```
while Counter.CountRequest(req) > budget:
    if memory items remain: drop oldest memory item; rebuild req; continue
    if more than one exchange remains: drop oldest exchange; rebuild req; continue
    truncate content of the oldest history message; rebuild req
if still over budget: return ErrContextOverflow
```

The system prompt is never dropped or truncated; tool specs are never dropped.
`ErrContextOverflow` is returned if the system prompt + tool specs alone exceed
the budget. Content truncation is **UTF-8 safe**: it never splits a code point;
trailing partial bytes are trimmed.

Tool results are truncated to `MaxToolResult` before being appended.

### 8.5 Event contract

- `EventRunStarted` once, before the first provider call.
- Streaming: `EventTextDelta` per delta; `EventToolCall` per complete tool call.
- Non-streaming: one `EventTextDelta` with the full text, then `EventToolCall`
  per call.
- `EventToolStarted` before each tool execution, then `EventToolResult` after.
  `EventToolResult.Err` is set when the tool failed; `Text` carries the output.
- `EventContextTruncated` whenever truncation drops content.
- `EventError` before returning an error.
- `EventRunCompleted` when the loop finishes normally, **including a strategy
  stop**. It is not emitted on failure.

**`EventError` semantics.** `EventError` is emitted exactly once, immediately
before `Run` returns a terminal error. It is NOT emitted for retryable provider
attempts that will be retried, NOT for tool errors that are returned as tool
messages without failing the run, NOT for event-handler errors. A panic in the
`EventError` handler is recovered; the result is
`errors.Join(originalErr, handlerPanicErr)` — both inspectable via `errors.Is`;
no recursive `EventError` emission. Similarly, a panic in the `EventRunCompleted` handler is
recovered and returned, with no recursive emission. Handler panics on any event
are recovered and returned as an error; no `_ = e.emit` swallowing.

**Streaming usage.** A streaming provider may emit `EventUsage` (or any event
carrying `Usage`) with a final usage payload; the engine captures it into
`Response.Usage`. If a provider does not report streaming usage, `Usage` is
**unknown**, not asserted to be zero.

`EventToolCall` is emitted only on the provider path (the model produced a
call). The engine never re-emits it; execution is reported through
`EventToolStarted` / `EventToolResult`. No event is emitted twice for the same
thing, and handlers can rely on the ordering:

```
RunStarted, [TextDelta]*, [ToolCall]*, [ToolStarted, ToolResult]*, RunCompleted
```

Handler contract: called synchronously, in order, on the engine's goroutine;
must not block (push to your own channel for async work); panics are recovered
and returned from `Run` as an error; never called concurrently.

## 9. Revision notes

### 9.1 History and long-term memory are separate
Two interfaces with different jobs: `history.History` (sequential transcript,
always used, engine-managed, write-through) and `memory.Memory`
(relevance-recalled items, optional, app-managed writes). Neither is expressed
in terms of the other. `core.Message` is shared only as a data type.

### 9.2 Streaming: moved from `iter.Seq` to a callback
`iter.Seq` was rejected: the `error` return is nearly useless (the HTTP call is
lazy), errors become values a consumer can silently drop, and cleanup on early
`break` depends on provider discipline. The callback form gives direct error
propagation, context cancellation, a way for the consumer to abort by returning
an error, and no goroutine. `Streamer` is optional, so a custom provider only
needs `Complete`.

### 9.3 Retry/fallback limits
Enumerated in §8.2. Retry only idempotent LLM calls, never after partial output,
never on cancellation or consumer abort, only retryable statuses, bounded by
`Attempts × providers`, backoff capped with jitter, tools never retried.

### 9.4 Token budget across providers
`Counter.Count(text)` was not enough: a request also pays for role markers, JSON
structure, tool specifications, and the provider's chat template. The interface
is now `Counter.CountRequest(req)`, which sees the whole assembled request, so
a provider with its own tokenizer can account for its exact format. Default is
`HeuristicCounter` (bytes/4 plus fixed structural overhead). Provider-reported
`Capabilities.MaxContext`, explicit clamping of a user budget to provider
capacity, and exchange-boundary truncation.

### 9.5 Event handler panic/blocking
Synchronous, ordered, non-blocking by contract; panics recovered; runs
serialized; context-aware slot acquisition; top-level recover in `Run`.

### 9.6 `NewTool[T]` schema without heavy dependencies
Reflection over `T` supports struct fields, `json` name tags, primitives, slices,
nested structs, pointers. Tag convention: `jsonschema:"description=...;optional"`
(optional also inferred from pointers and `omitempty`), and
`jsonschema:"required"` to force. Required fields are validated against the raw
JSON object. Anything beyond that uses `NewRawTool`. Zero external dependencies.

### 9.7 Independent review resolutions
A fresh reviewer read this document and checked architecture, API ergonomics,
dependency boundaries, and implementation risks. Their findings were resolved
as follows:

| Finding | Resolution |
|---|---|
| Tool error policy was undefined | Errors are fed back to the model as tool messages; run continues (§8.1). |
| Transcript could be left invalid after abort | `abort()` repairs unanswered tool calls (§8.1). |
| Root ↔ built-ins boundary contradicted itself | Root does not import built-ins; users import them (§5, §7.2). |
| `RunResult.Messages` undefined | Only this run's messages (§7.1, §8.1). |
| No per-provider model for fallback | Model is owned by each provider; `Config.Model` overrides (§7.2). |
| User budget vs. provider capacity contradiction | Explicit clamp; `ErrContextOverflow` if impossible (§8.4). |
| `Capabilities.ToolCalling` unused | If false, tools are omitted from the request (§8.1). |
| "Repeated batch" undefined | All prior batches, ordered name+args, IDs excluded (§8.1). |
| Truncation could orphan tool pairing | Exchange-boundary truncation (§8.4). |
| Network-error classification undefined | `TransportError` wrapper + `net.Error` sniff (§7.2). |
| Mutex wait ignored cancellation | Context-aware select (§7.7). |
| Consumer abort could trigger fallback | `core.ErrStreamAborted` is never retried (§8.2). |
| Backoff overflow / thundering herd | Capped at 30s with ±10% jitter (§8.2). |
| Registry lock held during tool execution | Lock only for lookup (§8.3). |
| `NewRegistry` duplicate semantics inconsistent | First wins; `Register` errors (§7.3). |
| Event sequence undefined | Full contract in §8.5. |
| `MemoryLimit` missing from defaults | Added (5). |

A second pass by the same reviewer checked the five follow-ups below. They are
resolved in §7.6, §8.1, §8.4, §8.5, and §7.2 respectively:

| Follow-up | Resolution |
|---|---|
| `SingleTurn` could leave a tool call without a result | Tools execute before `Continue` is asked; a strategy stop can no longer leave an incomplete transcript. `RunResult.Stopped` reports it honestly (§7.6, §8.1). |
| In-batch tool dedupe could drop legitimate work | Removed. Every call runs once; the repeated-batch guard remains (§8.1, §8.2). |
| `EventToolCall` was used for both provider and engine events | `EventToolCall` is provider-only; `EventToolStarted`/`EventToolResult` are engine-only (§7.1, §8.5). |
| `Counter.Count(text)` ignored tool specs and format overhead | Replaced with `Counter.CountRequest(req)` (§7.2, §8.4). |
| `CompleteFromStream` contract unclear | `Complete` is mandatory; streaming-only providers implement it via the helper (§7.2). |

## 10. Testing strategy

- **Unit:** schema builder (table-driven), registry, history/memory stores,
  execution strategies, `IsRetryable`, context truncation (including
  exchange-boundary pairing).
- **Engine:** scripted fake provider (streaming and non-streaming), fake tools;
  termination, dispatch, repeated-call guard, retry/fallback, cancellation,
  consumer abort, panic recovery, budget overflow, abort repair, and
  strategy-stop transcript validity.
- **Integration:** `httptest` servers emulating Ollama NDJSON and OpenAI SSE;
  assert outbound request shape and inbound parsing; recorded fixtures.
- **Offline examples:** `examples/simple` runs against a fake provider so
  `go run ./examples/simple` works with no network or Ollama.
- CI runs with `-race`. No network in tests. A `go list -deps` test asserts the
  dependency rules in §5.

## 11. Documentation and examples

- `README.md`: quickstart (minimal + tool + streaming event handling).
- `docs/architecture.md`: layers, dependency rules, loop, retry rules.
- `examples/simple/main.go`: offline.
- `examples/ollama/main.go`: local Ollama (gated by env var).
- Package-level doc comments on every exported identifier.

## 12. Phases

1. **Foundations:** `go.mod`, `core`, provider/history/memory/execution
   interfaces, in-memory implementations, tool + schema builder. Tests.
2. **Engine:** loop, provider chain, retry/fallback, dispatch, context assembly,
   events, abort repair. Tests with fakes.
3. **Providers:** Ollama and OpenAI-compatible. Integration tests.
4. **Facade:** options, aliases, `Agent`, defaults, examples, README.
5. **Hardening:** architecture doc, end-to-end validation, `-race`, edge cases.

Each phase ships working code, tests, and docs; no placeholders.

## 13. Risks

| Risk | Mitigation |
|---|---|
| Reflection schema limits | Bounded convention + `NewRawTool` escape hatch |
| Token estimation error | `Counter.CountRequest` + provider-supplied counters |
| Provider API drift | Integration tests with fixtures; capability flags |
| Weak models repeat tool calls | Repeated-batch guard + clear errors |
| Streaming parser edge cases | Fixture-driven integration tests |
| Tool failures spiral | Errors fed back to the model; iteration cap bounds the loop |
| Scope creep | This document is the MVP contract; deferrals are explicit |

## 14. Builder's calls (made by the designer, open to correction)

- Module path `github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure`
  is confirmed.
- Callback streaming instead of `iter.Seq`.
- `history` and `memory` as separate packages.
- Provider is required; no implicit localhost default.
- Root does not import built-in implementations.
- Model is owned by each provider; `Config.Model` is a global override.
- Tool errors are fed back to the model; they do not abort the run.
- Aborts repair the transcript with synthetic error tool messages.
- Event handler is synchronous and non-blocking by contract.
- User context budget is clamped to provider capacity.
- `go.mod` declares Go 1.22.
- No external dependencies in MVP.
- `execution.MaxIterations` was dropped; the cap is configuration.
- Zero-value `Event` struct rather than a typed event hierarchy.
- Tool calls execute before `Execution.Continue` is consulted, so a strategy
  stop cannot leave an incomplete transcript.
- In-batch tool deduplication was removed; the repeated-batch guard remains.
- `Counter.CountRequest` replaces `Counter.Count`.
- `Complete` stays mandatory; streaming-only providers use `CompleteFromStream`.
- `SingleTurn` means one iteration (one provider call plus its tool round), not
  "no tools".

## 15. Left to the builder

- Exact file-level layout inside `internal/engine`.
- Fixture payload details for provider tests.
- Doc wording and example polish.
- `Agent.Close` has an explicit lifecycle contract (§7.7); `engine.Close` is a
  no-op hook for graceful shutdown in MVP.


**Usage semantics.** core.Response.Usage, core.Event.Usage, and core.RunResult.Usage are *core.Usage. nil = unavailable; non-nil zero = known zero; non-nil = known. A run's RunResult.Usage is non-nil only if every relevant provider response reported usage; partial aggregation is never presented as a complete total.
