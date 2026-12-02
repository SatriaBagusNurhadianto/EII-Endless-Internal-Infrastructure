package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/memory"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/tool"
)

// Run executes the agent loop. Writes through to History. `runMessages`
// collects only this run's messages. On error it repairs any unanswered tool
// calls and returns (nil, err).
//
// Event handler panics are recovered by emit and returned as an error; no
// event handler panic is silently ignored. EventError is emitted once for a
// terminal failure; EventRunCompleted once on success; a panic in the
// EventError/EventRunCompleted handler is recovered and returned, with no
// recursive event emission.
func (e *Engine) Run(ctx context.Context, input string) (result *core.RunResult, err error) {
	var transcript []core.Message
	var runMessages []core.Message
	var pending []core.ToolCall

	defer func() {
		if rec := recover(); rec != nil {
			result = nil
			err = errPanic(rec)
		}
		if err != nil {
			e.repair(ctx, pending, err)
			if emitErr := e.emit(core.Event{Type: core.EventError, Err: err}); emitErr != nil {
				err = errors.Join(err, emitErr) // preserve original + handler panic
			}
		}
	}()

	result = &core.RunResult{}

	if hist := e.deps.History; hist != nil {
		prior, herr := hist.Messages(ctx)
		if herr != nil {
			return nil, herr
		}
		transcript = append(transcript, prior...)
	}

	user := core.Message{Role: core.RoleUser, Content: input}
	transcript = append(transcript, user)
	runMessages = append(runMessages, user)
	e.appendToHistory(ctx, user)

	if err := e.emit(core.Event{Type: core.EventRunStarted}); err != nil {
		return nil, err
	}

	providers := e.providers()

	var acc usageAcc
	acc.complete = true

	state := core.LoopState{MaxIterations: e.deps.MaxIterations}
	seenBatches := make(map[string]bool)

	for {
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}
		state.Iterations++

		var memoryItems []memory.Item
		if e.deps.Memory != nil {
			if items, merr := e.deps.Memory.Recall(ctx, input, e.deps.MemoryLimit); merr == nil {
				memoryItems = items
			}
		}

		buildReq := func(p provider.Provider) (*core.Request, error) {
			caps := p.Capabilities()
			req, truncated, err := assemble(assembleRequest{
				SystemPrompt: e.deps.SystemPrompt,
				Transcript:   transcript,
				MemoryItems:  memoryItems,
				Tools:        e.deps.Tools,
				MaxContext:   caps.MaxContext,
				MaxTokens:    e.deps.MaxTokens,
				Budget:       e.deps.ContextBudget,
				Counter:      e.deps.Counter,
				ToolCalling:  caps.ToolCalling,
			})
			if err != nil {
				return nil, err
			}
			req.Model = e.deps.Model
			req.MaxTokens = e.deps.MaxTokens
			if truncated {
				result.Truncated = true
				if err := e.emit(core.Event{Type: core.EventContextTruncated}); err != nil {
					return nil, err
				}
			}
			return req, nil
		}

		emit := func(ev core.Event) error { return e.emit(ev) }
		resp, cerr := call(ctx, providers, e.deps.Retry, emit, buildReq)
		if cerr != nil {
			return nil, cerr
		}

		acc.saw = true
		if resp.Usage != nil {
			acc.total.PromptTokens += resp.Usage.PromptTokens
			acc.total.CompletionTokens += resp.Usage.CompletionTokens
			acc.total.TotalTokens += resp.Usage.TotalTokens
		} else {
			acc.complete = false
		}

		assistant := resp.Message
		if assistant.Role == "" {
			assistant.Role = core.RoleAssistant
		}
		transcript = append(transcript, assistant)
		runMessages = append(runMessages, assistant)
		e.appendToHistory(ctx, assistant)

		calls := assistant.ToolCalls
		if len(calls) == 0 {
			result.Usage = totalUsage(&acc)
			return e.finish(result, transcript, runMessages, state, false)
		}

		sig := batchSignature(calls)
		if seenBatches[sig] {
			return nil, core.ErrRepeatedToolCall
		}
		seenBatches[sig] = true

		state.LastToolCalls = len(calls)

		pending = append(pending[:0], calls...)
		for _, c := range calls {
			if err := e.emit(core.Event{Type: core.EventToolStarted, ToolCall: &c}); err != nil {
				return nil, err
			}

			out, terr := e.executeTool(ctx, c)
			if terr != nil {
				out = "ERROR: " + terr.Error()
			}
			out = truncateResult(out, e.deps.MaxToolResult)

			msg := core.Message{Role: core.RoleTool, Content: out, ToolCallID: c.ID, Name: c.Name}
			transcript = append(transcript, msg)
			runMessages = append(runMessages, msg)
			e.appendToHistory(ctx, msg)

			pending = removePending(pending, c.ID)

			if err := e.emit(core.Event{Type: core.EventToolResult, ToolCall: &c, Text: out, Err: terr}); err != nil {
				return nil, err
			}
		}

		if !e.deps.Execution.Continue(state) {
			result.Usage = totalUsage(&acc)
			return e.finish(result, transcript, runMessages, state, true)
		}
	}
}

func (e *Engine) finish(result *core.RunResult, transcript, runMessages []core.Message, state core.LoopState, stopped bool) (*core.RunResult, error) {
	result.Text = lastAssistantText(transcript)
	result.Messages = runMessages
	result.Iterations = state.Iterations
	result.Stopped = stopped
	if err := e.emit(core.Event{Type: core.EventRunCompleted, Message: &core.Message{Role: core.RoleAssistant, Content: result.Text}}); err != nil {
		return nil, err
	}
	return result, nil
}

// usageAcc accumulates usage across all provider responses in a run.
type usageAcc struct {
	total    core.Usage
	complete bool
	saw      bool
}

// totalUsage returns non-nil only if every relevant response reported usage.
func totalUsage(acc *usageAcc) *core.Usage {
	if acc.saw && acc.complete {
		return &acc.total
	}
	return nil
}

func (e *Engine) appendToHistory(ctx context.Context, msg core.Message) {
	if hist := e.deps.History; hist != nil {
		_ = hist.Append(ctx, msg)
	}
}

func (e *Engine) executeTool(ctx context.Context, call core.ToolCall) (string, error) {
	toolCtx := ctx
	if e.deps.ToolTimeout > 0 {
		var cancel context.CancelFunc
		toolCtx, cancel = context.WithTimeout(ctx, e.deps.ToolTimeout)
		defer cancel()
	}
	if e.deps.Tools == nil {
		return "", &tool.ToolError{Name: call.Name, Err: tool.ErrToolNotFound}
	}
	return e.deps.Tools.Execute(toolCtx, call)
}

func (e *Engine) repair(ctx context.Context, pending []core.ToolCall, reason error) {
	for _, c := range pending {
		msg := core.Message{
			Role:       core.RoleTool,
			Content:    "ERROR: run aborted: " + reason.Error(),
			ToolCallID: c.ID,
			Name:       c.Name,
		}
		e.appendToHistory(ctx, msg)
	}
}

func removePending(pending []core.ToolCall, id string) []core.ToolCall {
	out := pending[:0]
	for _, c := range pending {
		if c.ID == id {
			continue
		}
		out = append(out, c)
	}
	return out
}

func lastAssistantText(transcript []core.Message) string {
	for i := len(transcript) - 1; i >= 0; i-- {
		if transcript[i].Role == core.RoleAssistant {
			return transcript[i].Content
		}
	}
	return ""
}

func truncateResult(s string, max int) string {
	return truncateUTF8(s, max)
}

func truncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	s = s[:maxBytes]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

func batchSignature(calls []core.ToolCall) string {
	parts := make([]string, len(calls))
	for i, c := range calls {
		parts[i] = c.Name + "\x00" + canonicalJSON(c.Args)
	}
	return strings.Join(parts, "\x01")
}

func canonicalJSON(raw json.RawMessage) string {
	var buf bytes.Buffer
	if json.Compact(&buf, raw) == nil {
		return buf.String()
	}
	return string(raw)
}
