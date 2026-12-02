# EII — Endless Internal Infrastructure

A Go framework for AI agent harnesses. Developer **configures** an agent; EII
owns the internal infrastructure: execution loop, provider communication, tool
dispatch, context assembly, conversation history, long-term memory,
retry/fallback, lifecycle, and events.

Go >= 1.22. **Zero external dependencies.** Module:
`github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure`.

## Minimal

```go
agent, err := eii.NewAgent(eii.WithProvider(ollama.New(ollama.WithModel("qwen2.5:7b"))))
if err != nil { panic(err) }
defer agent.Close()

res, err := agent.Run(ctx, "Analyze this project")
```

## Tool

```go
type readArgs struct{ Path string `json:"path" jsonschema:"required"` }

eii.NewTool("read_file", "Read a file", func(ctx context.Context, a readArgs) (string, error) {
    return string(os.ReadFile(a.Path))
})
```

## Streaming events

```go
eii.WithEventHandler(func(ev eii.Event) {
    switch ev.Type {
    case eii.EventTextDelta: fmt.Print(ev.Text)
    case eii.EventToolStarted: /* ... */
    case eii.EventToolResult:  /* ... */
    case eii.EventError:        /* terminal */
    }
})
```
Handler is synchronous, ordered, non-blocking; panics recovered + returned.

## Defaults

History=in-memory; Memory=none; MemoryLimit=5; MaxToolResult=100000;
Execution=Autonomous; MaxIterations=10; ContextBudget=0; Counter=Heuristic;
Retry=3/200ms; ToolTimeout=0. **Provider required.** Functional options `eii.With*`.
See `docs/architecture.md`.

## Lifecycle

`Run` concurrency-safe; serialized. `Close` idempotent; returns immediately;
does not cancel an active run; after `Close`, `Run` returns `eii.ErrAgentClosed`.
`Response`/`Event`/`RunResult.Usage *core.Usage`: nil=unknown; non-nil zero=known zero.

## Examples

`go run ./examples/simple` (offline); `OLLAMA_MODEL=... go run ./examples/ollama`.

## Coverage gate

`go run ./scripts/coverage-check` (fails < 80%).

## Architecture

See `docs/architecture.md`. Spec `docs/superpowers/specs/`. Plan `docs/superpowers/plans/`.
