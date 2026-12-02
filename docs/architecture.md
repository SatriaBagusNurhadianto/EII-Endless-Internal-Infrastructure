# EII Architecture

## Layers (Approach A)

One Go module. Leaf `core`. Domain packages. Internal engine. Root facade.

```
eii (root facade) -> core + provider + tool + history + memory + execution + internal/engine
internal/engine    -> core + provider + tool + history + memory + execution
provider/ollama    -> provider + core
provider/openai    -> provider + core
history/inmemory   -> history + core
memory/inmemory    -> memory
```

## Dependency rules

1. `core` imports stdlib only.
2. `provider`, `tool`, `history`, `memory`, `execution` import `core` + stdlib.
3. `internal/engine` imports `core` + domain packages.
4. root `eii` does not import `internal/` publicly nor built-ins.
5. No cycles. No external modules.

## Loop (spec §8.1)

`Run`: write-through history; assemble per-provider request; `call` (retry +
fallback); execute **all** tool calls before `Execution.Continue`; repeated-batch
guard; tool errors fed back; `Stopped`; `abort()` repairs unanswered tool calls;
events; top-level recover.

## Retry (spec §8.2)

`Attempts` total per provider; fallback ordered; no retry after partial output;
no retry on cancellation or `ErrStreamAborted`; retryable = transport/429/5xx;
bounded `Attempts × providers`; per-provider capability check (tool-calling +
context); incompatible provider skipped.

## Events (spec §8.5)

Synchronous, ordered. `EventToolCall` provider-only; `EventToolStarted`/
`EventToolResult` engine-only. `EventError` once terminal; `EventRunCompleted`
once on success; handler panic recovered; `EventError` handler panic →
`errors.Join`; no recursion.

## Usage

`Response.Usage`, `Event.Usage`, `RunResult.Usage *core.Usage`. nil=unknown;
non-nil zero=known-zero; `RunResult.Usage` non-nil only if all relevant
responses report.

## Memory

`history.History` (transcript, engine-managed, write-through, deep copy) vs
`memory.Memory` (relevance recall, app-managed writes, `Metadata map[string]any`
recursive deep copy for supported types; unknown passthrough not guaranteed).

## Lifecycle

See spec §7.7. `Run` admission + `Close` linearization via `mu`. `sync.Once`.

## Not in MVP

scheduling, multi-agent, observability sinks, storage backends, approval,
middleware, structured output, compaction, built-in tools, plugins, public
engine API.
