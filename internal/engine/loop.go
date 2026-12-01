package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/memory"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/tool"
)

// Run executes the agent loop. Writes through to History. `runMessages`
// collects only this run's messages. On error it repairs any unanswered tool
// calls and returns (nil, err).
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
	primaryCaps := providers[0].Capabilities()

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

		req, truncated, aerr := assemble(assembleRequest{
			SystemPrompt: e.deps.SystemPrompt,
			Transcript:   transcript,
			MemoryItems:  memoryItems,
			Tools:        e.deps.Tools,
			MaxContext:   primaryCaps.MaxContext,
			MaxTokens:    e.deps.MaxTokens,
			Budget:       e.deps.ContextBudget,
			Counter:      e.deps.Counter,
			ToolCalling:  primaryCaps.ToolCalling,
		})
		if aerr != nil {
			return nil, aerr
		}
		req.Model = e.deps.Model
		req.MaxTokens = e.deps.MaxTokens

		if truncated {
			result.Truncated = true
			if err := e.emit(core.Event{Type: core.EventContextTruncated}); err != nil {
				return nil, err
			}
		}

		emitFn := func(ev core.Event) { _ = e.emit(ev) }
		resp, cerr := call(ctx, providers, req, e.deps.Retry, emitFn)
		if cerr != nil {
			return nil, cerr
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
			return e.finish(result, transcript, runMessages, resp, state, false), nil
		}

		sig := batchSignature(calls)
		if seenBatches[sig] {
			return nil, core.ErrRepeatedToolCall
		}
		seenBatches[sig] = true

		state.LastToolCalls = len(calls)

		pending = append(pending[:0], calls...)
		for _, c := range calls {
			_ = e.emit(core.Event{Type: core.EventToolStarted, ToolCall: &c})

			out, terr := e.executeTool(ctx, c)
			if terr != nil {
				out = "ERROR: " + terr.Error()
			}
			out = truncateResult(out, e.deps.MaxToolResult)

			msg := core.Message{Role: core.RoleTool, Content: out, ToolCallID: c.ID, Name: c.Name}
			transcript = append(transcript, msg)
			runMessages = append(runMessages, msg)
			e.appendToHistory(ctx, msg)

			_ = e.emit(core.Event{Type: core.EventToolResult, ToolCall: &c, Text: out, Err: terr})

			pending = removePending(pending, c.ID)
		}

		if !e.deps.Execution.Continue(state) {
			return e.finish(result, transcript, runMessages, resp, state, true), nil
		}
	}
}

func (e *Engine) finish(result *core.RunResult, transcript, runMessages []core.Message, resp *core.Response, state core.LoopState, stopped bool) *core.RunResult {
	result.Text = lastAssistantText(transcript)
	result.Messages = runMessages
	if resp != nil {
		result.Usage = resp.Usage
	}
	result.Iterations = state.Iterations
	result.Stopped = stopped
	_ = e.emit(core.Event{Type: core.EventRunCompleted, Message: &core.Message{Role: core.RoleAssistant, Content: result.Text}})
	return result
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
	if max > 0 && len(s) > max {
		return s[:max]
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
