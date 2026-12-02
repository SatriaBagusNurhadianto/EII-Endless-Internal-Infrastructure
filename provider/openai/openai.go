// Package openai implements a provider.Provider for OpenAI-compatible
// /chat/completions endpoints. It does not imply identical behavior to Ollama.
package openai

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

// Option configures the provider.
type Option func(*Provider)

// WithModel sets the model. Required.
func WithModel(s string) Option { return func(p *Provider) { p.model = s } }

// WithBaseURL sets the API base URL (no trailing slash). Required.
func WithBaseURL(s string) Option { return func(p *Provider) { p.baseURL = strings.TrimRight(s, "/") } }

// WithAPIKey sets a bearer token.
func WithAPIKey(s string) Option { return func(p *Provider) { p.apiKey = s } }

// WithHTTPClient injects an *http.Client.
func WithHTTPClient(c *http.Client) Option { return func(p *Provider) { p.client = c } }

// WithStreaming toggles streaming. Default true.
func WithStreaming(b bool) Option { return func(p *Provider) { p.streaming = b } }

// Provider is an OpenAI-compatible provider.
type Provider struct {
	model     string
	baseURL   string
	apiKey    string
	client    *http.Client
	streaming bool
}

// New constructs an OpenAI-compatible provider. WithModel + WithBaseURL required.
func New(opts ...Option) (*Provider, error) {
	p := &Provider{client: &http.Client{}, streaming: true}
	for _, o := range opts {
		o(p)
	}
	if p.model == "" {
		return nil, fmt.Errorf("openai: WithModel is required")
	}
	if p.baseURL == "" {
		return nil, fmt.Errorf("openai: WithBaseURL is required")
	}
	if p.client == nil {
		p.client = &http.Client{}
	}
	return p, nil
}

// Name implements provider.Provider.
func (p *Provider) Name() string { return "openai-compatible" }

// Capabilities implements provider.Provider.
func (p *Provider) Capabilities() core.Capabilities {
	return core.Capabilities{Streaming: p.streaming, ToolCalling: true, MaxContext: 0}
}

func (p *Provider) endpoint() string { return p.baseURL + "/chat/completions" }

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
	Name      string `json:"name"`
	Arguments string `json:"arguments"` // OpenAI: JSON-encoded string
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
			wm.ToolCalls = append(wm.ToolCalls, wireToolCall{ID: tc.ID, Type: "function", Function: wireToolCallFn{Name: tc.Name, Arguments: string(rawOrEmpty(tc.Args))}})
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

func argsStringToRaw(s string) json.RawMessage {
	s = strings.TrimSpace(s)
	if s == "" {
		return json.RawMessage("{}")
	}
	if json.Valid([]byte(s)) {
		return json.RawMessage(s)
	}
	return json.RawMessage("{}")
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
	if p.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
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

func (p *Provider) buildBody(req *core.Request, stream bool) chatRequest {
	return chatRequest{Model: p.model, Messages: toWireMessages(req.Messages), Tools: toWireTools(req.Tools), Stream: stream}
}

type openAIChatResponse struct {
	Choices []openAIChoice `json:"choices"`
	Usage   *openAIUsage   `json:"usage"`
}

type openAIChoice struct {
	Message openAIMessage `json:"message"`
	Delta   openAIMessage `json:"delta"`
	Finish  string        `json:"finish_reason"`
}

type openAIMessage struct {
	Role      string         `json:"role"`
	Content   *string        `json:"content"`
	ToolCalls []wireToolCall `json:"tool_calls"`
}

type openAIUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

func contentStr(c *string) string {
	if c == nil {
		return ""
	}
	return *c
}

func parseToolCalls(raw []wireToolCall) []core.ToolCall {
	var out []core.ToolCall
	for _, tc := range raw {
		out = append(out, core.ToolCall{ID: tc.ID, Name: tc.Function.Name, Args: argsStringToRaw(tc.Function.Arguments)})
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
	var parsed openAIChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, &provider.TransportError{Provider: p.Name(), Err: err}
	}
	var msg openAIMessage
	if len(parsed.Choices) > 0 {
		msg = parsed.Choices[0].Message
	}
	core_msg := core.Message{Role: core.RoleAssistant, Content: contentStr(msg.Content), ToolCalls: parseToolCalls(msg.ToolCalls)}
	var usage *core.Usage
	if parsed.Usage != nil {
		usage = &core.Usage{PromptTokens: parsed.Usage.PromptTokens, CompletionTokens: parsed.Usage.CompletionTokens, TotalTokens: parsed.Usage.TotalTokens}
	}
	return &core.Response{Message: core_msg, Usage: usage}, nil
}

// streaming tool-call accumulator
type streamToolAcc struct {
	id   string
	name string
	args strings.Builder
}

// maxFrame bounds a single SSE data frame. Oversized frames return an error.
const maxFrame = 4 * 1024 * 1024

// Stream implements provider.Streamer (SSE streaming).
func (p *Provider) Stream(ctx context.Context, req *core.Request, handle func(core.Event) error) error {
	resp, err := p.post(ctx, p.buildBody(req, true))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := p.checkStatus(resp); err != nil {
		return err
	}

	accs := map[int]*streamToolAcc{}
	var order []int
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
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		// streaming tool calls may arrive in fragments by index
		var raw struct {
			Choices []struct {
				Delta struct {
					Content   *string `json:"content"`
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Type     string `json:"type"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *openAIUsage `json:"usage"`
		}
		if err := json.Unmarshal([]byte(data), &raw); err != nil {
			return fmt.Errorf("openai: malformed SSE data: %w", err)
		}

		if len(raw.Choices) > 0 {
			d := raw.Choices[0].Delta
			if d.Content != nil && *d.Content != "" {
				if err := handle(core.Event{Type: core.EventTextDelta, Text: *d.Content, Provider: p.Name()}); err != nil {
					return err
				}
			}
			for _, tc := range d.ToolCalls {
				idx := tc.Index
				a, ok := accs[idx]
				if !ok {
					a = &streamToolAcc{}
					accs[idx] = a
					order = append(order, idx)
				}
				if tc.ID != "" {
					a.id = tc.ID
				}
				if tc.Function.Name != "" {
					a.name = tc.Function.Name
				}
				a.args.WriteString(tc.Function.Arguments)
			}
		}
		if raw.Usage != nil {
			usage = &core.Usage{PromptTokens: raw.Usage.PromptTokens, CompletionTokens: raw.Usage.CompletionTokens, TotalTokens: raw.Usage.TotalTokens}
		}
	}
	if err := scanner.Err(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, bufio.ErrTooLong) {
			return fmt.Errorf("openai: streaming frame exceeds max %d bytes", maxFrame)
		}
		return &provider.TransportError{Provider: p.Name(), Err: err}
	}

	for _, idx := range order {
		a := accs[idx]
		call := core.ToolCall{ID: a.id, Name: a.name, Args: argsStringToRaw(a.args.String())}
		if err := handle(core.Event{Type: core.EventToolCall, ToolCall: &call, Provider: p.Name()}); err != nil {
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
