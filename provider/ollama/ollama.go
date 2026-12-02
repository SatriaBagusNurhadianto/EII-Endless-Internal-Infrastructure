// Package ollama implements a provider.Provider for Ollama's native /api/chat.
package ollama

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
)

var _ provider.Provider = (*Provider)(nil)
var _ provider.Streamer = (*Provider)(nil)

const defaultBaseURL = "http://localhost:11434"

// maxFrame bounds a single streaming line/frame. Oversized frames return an
// error; nothing is truncated or dropped silently.
const maxFrame = 4 * 1024 * 1024

// Option configures the provider.
type Option func(*Provider)

// WithModel sets the model. Required.
func WithModel(s string) Option { return func(p *Provider) { p.model = s } }

// WithBaseURL sets the Ollama base URL. Default http://localhost:11434.
func WithBaseURL(s string) Option { return func(p *Provider) { p.baseURL = strings.TrimRight(s, "/") } }

// WithHTTPClient injects an *http.Client.
func WithHTTPClient(c *http.Client) Option { return func(p *Provider) { p.client = c } }

// WithStreaming toggles streaming. Default true.
func WithStreaming(b bool) Option { return func(p *Provider) { p.streaming = b } }

// Provider is an Ollama provider.
type Provider struct {
	model     string
	baseURL   string
	client    *http.Client
	streaming bool
}

// New constructs an Ollama provider. WithModel is required.
func New(opts ...Option) (*Provider, error) {
	p := &Provider{baseURL: defaultBaseURL, client: &http.Client{}, streaming: true}
	for _, o := range opts {
		o(p)
	}
	if p.model == "" {
		return nil, fmt.Errorf("ollama: WithModel is required")
	}
	if p.client == nil {
		p.client = &http.Client{}
	}
	return p, nil
}

// Name implements provider.Provider.
func (p *Provider) Name() string { return "ollama" }

// Capabilities implements provider.Provider.
func (p *Provider) Capabilities() core.Capabilities {
	return core.Capabilities{Streaming: p.streaming, ToolCalling: true, MaxContext: 0}
}

func (p *Provider) endpoint() string { return p.baseURL + "/api/chat" }

func (p *Provider) httpClient() *http.Client { return p.client }

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []wireMessage `json:"messages"`
	Tools    []wireTool    `json:"tools,omitempty"`
	Stream   bool          `json:"stream"`
}

type wireMessage struct {
	Role       string         `json:"role"`
	Content    string         `json:"content"`
	ToolCalls  []wireToolCall `json:"tool_calls,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
	Name       string         `json:"name,omitempty"`
}

type wireToolCall struct {
	ID       string         `json:"id,omitempty"`
	Type     string         `json:"type,omitempty"`
	Function wireToolCallFn `json:"function"`
}

type wireToolCallFn struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type wireTool struct {
	Type     string         `json:"type"`
	Function wireToolSpecFn `json:"function"`
}

type wireToolSpecFn struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

func toWireMessages(msgs []core.Message) []wireMessage {
	out := make([]wireMessage, 0, len(msgs))
	for _, m := range msgs {
		wm := wireMessage{Role: string(m.Role), Content: m.Content, ToolCallID: m.ToolCallID, Name: m.Name}
		for _, tc := range m.ToolCalls {
			wm.ToolCalls = append(wm.ToolCalls, wireToolCall{ID: tc.ID, Type: "function", Function: wireToolCallFn{Name: tc.Name, Arguments: rawOrEmpty(tc.Args)}})
		}
		out = append(out, wm)
	}
	return out
}

func toWireTools(specs []core.ToolSpec) []wireTool {
	if len(specs) == 0 {
		return nil
	}
	out := make([]wireTool, 0, len(specs))
	for _, s := range specs {
		out = append(out, wireTool{Type: "function", Function: wireToolSpecFn{Name: s.Name, Description: s.Description, Parameters: s.Parameters}})
	}
	return out
}

func rawOrEmpty(raw json.RawMessage) json.RawMessage {
	if len(bytes.TrimSpace(raw)) == 0 {
		return json.RawMessage("{}")
	}
	return raw
}

func (p *Provider) buildBody(req *core.Request, stream bool) chatRequest {
	return chatRequest{Model: p.model, Messages: toWireMessages(req.Messages), Tools: toWireTools(req.Tools), Stream: stream}
}

func (p *Provider) post(ctx context.Context, body chatRequest) (*http.Response, error) {
	buf, err := json.Marshal(body)
	if err != nil {
		return nil, &provider.TransportError{Provider: p.Name(), Err: err}
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint(), bytes.NewReader(buf))
	if err != nil {
		return nil, &provider.TransportError{Provider: p.Name(), Err: err}
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := p.httpClient().Do(httpReq)
	if err != nil {
		return nil, &provider.TransportError{Provider: p.Name(), Err: err}
	}
	return resp, nil
}

func (p *Provider) checkStatus(resp *http.Response) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	b, _ := io.ReadAll(resp.Body)
	return &provider.StatusError{Provider: p.Name(), StatusCode: resp.StatusCode, Err: fmt.Errorf("%s", strings.TrimSpace(string(b)))}
}

type ollamaChatResponse struct {
	Message ollamaMessage `json:"message"`
	Done    bool          `json:"done"`
	// streaming terminal counts (pointers: absent != zero)
	PromptEvalCount *int `json:"prompt_eval_count"`
	EvalCount       *int `json:"eval_count"`
}

type ollamaMessage struct {
	Role      string         `json:"role"`
	Content   string         `json:"content"`
	ToolCalls []wireToolCall `json:"tool_calls"`
}

func parseToolCalls(raw []wireToolCall) []core.ToolCall {
	var out []core.ToolCall
	for _, tc := range raw {
		out = append(out, core.ToolCall{ID: tc.ID, Name: tc.Function.Name, Args: rawOrEmpty(tc.Function.Arguments)})
	}
	return out
}

// Complete implements provider.Provider (non-streaming).
func (p *Provider) Complete(ctx context.Context, req *core.Request) (*core.Response, error) {
	resp, err := p.post(ctx, p.buildBody(req, false))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if err := p.checkStatus(resp); err != nil {
		return nil, err
	}
	var parsed ollamaChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, &provider.TransportError{Provider: p.Name(), Err: err}
	}
	msg := core.Message{Role: core.RoleAssistant, Content: parsed.Message.Content, ToolCalls: parseToolCalls(parsed.Message.ToolCalls)}
	if parsed.PromptEvalCount != nil || parsed.EvalCount != nil {
		pt, ec := 0, 0
		if parsed.PromptEvalCount != nil {
			pt = *parsed.PromptEvalCount
		}
		if parsed.EvalCount != nil {
			ec = *parsed.EvalCount
		}
		usage := &core.Usage{PromptTokens: pt, CompletionTokens: ec, TotalTokens: pt + ec}
		return &core.Response{Message: msg, Usage: usage}, nil
	}
	return &core.Response{Message: msg, Usage: nil}, nil
}

// Stream implements provider.Streamer (NDJSON streaming).
func (p *Provider) Stream(ctx context.Context, req *core.Request, handle func(core.Event) error) error {
	resp, err := p.post(ctx, p.buildBody(req, true))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := p.checkStatus(resp); err != nil {
		return err
	}

	var calls []core.ToolCall
	var usage *core.Usage
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), maxFrame)
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var chunk ollamaChatResponse
		if err := json.Unmarshal([]byte(line), &chunk); err != nil {
			return fmt.Errorf("ollama: malformed NDJSON line: %w", err)
		}
		if chunk.Message.Content != "" {
			if err := handle(core.Event{Type: core.EventTextDelta, Text: chunk.Message.Content, Provider: p.Name()}); err != nil {
				return err
			}
		}
		if len(chunk.Message.ToolCalls) > 0 {
			calls = append(calls, parseToolCalls(chunk.Message.ToolCalls)...)
		}
		if chunk.Done && (chunk.PromptEvalCount != nil || chunk.EvalCount != nil) {
			pt, ec := 0, 0
			if chunk.PromptEvalCount != nil {
				pt = *chunk.PromptEvalCount
			}
			if chunk.EvalCount != nil {
				ec = *chunk.EvalCount
			}
			usage = &core.Usage{PromptTokens: pt, CompletionTokens: ec, TotalTokens: pt + ec}
		}
	}
	if err := scanner.Err(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, bufio.ErrTooLong) {
			return fmt.Errorf("ollama: streaming frame exceeds max %d bytes", maxFrame)
		}
		return &provider.TransportError{Provider: p.Name(), Err: err}
	}
	for i := range calls {
		if err := handle(core.Event{Type: core.EventToolCall, ToolCall: &calls[i], Provider: p.Name()}); err != nil {
			return err
		}
	}
	if usage != nil {
		if err := handle(core.Event{Type: core.EventUsage, Provider: p.Name(), Usage: usage}); err != nil {
			return err
		}
	}
	return nil
}
