package openai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
)

func TestOpenAICompleteAndRequestShape(t *testing.T) {
	var got map[string]any
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		auth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"content":"hi","tool_calls":[{"id":"1","type":"function","function":{"name":"read","arguments":"{\"path\":\"a\"}"}}]}}],"usage":{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3}}`)
	}))
	defer srv.Close()

	p, err := New(WithModel("m"), WithBaseURL(srv.URL), WithAPIKey("k"))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := p.Complete(context.Background(), &core.Request{Messages: []core.Message{{Role: core.RoleUser, Content: "x"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got["stream"] != false {
		t.Fatalf("stream=%v", got["stream"])
	}
	if auth != "Bearer k" {
		t.Fatalf("auth=%q", auth)
	}
	if resp.Message.Content != "hi" || len(resp.Message.ToolCalls) != 1 {
		t.Fatalf("resp=%+v", resp.Message)
	}
	if string(resp.Message.ToolCalls[0].Args) != `{"path":"a"}` {
		t.Fatalf("args=%s", resp.Message.ToolCalls[0].Args)
	}
	if resp.Usage.TotalTokens != 3 {
		t.Fatalf("usage=%+v", resp.Usage)
	}
}

func TestOpenAIStreamSSE(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\n"+
			"data: {\"choices\":[{\"delta\":{\"content\":\"b\"}}]}\n\n"+
			"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"1\",\"function\":{\"name\":\"read\",\"arguments\":\"{\\\"p\"}}]}}]}\n\n"+
			"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"ath\\\":\\\"a\\\"}\"}}]}}]}\n\n"+
			"data: [DONE]\n\n")
	}))
	defer srv.Close()

	p, _ := New(WithModel("m"), WithBaseURL(srv.URL), WithStreaming(true))
	var events []core.Event
	err := p.Stream(context.Background(), &core.Request{}, func(ev core.Event) error { events = append(events, ev); return nil })
	if err != nil {
		t.Fatal(err)
	}
	var texts int
	var calls []*core.ToolCall
	for _, ev := range events {
		switch ev.Type {
		case core.EventTextDelta:
			texts++
		case core.EventToolCall:
			calls = append(calls, ev.ToolCall)
		}
	}
	if texts != 2 {
		t.Fatalf("texts=%d", texts)
	}
	if len(calls) != 1 {
		t.Fatalf("calls=%d", len(calls))
	}
	if calls[0].Name != "read" || string(calls[0].Args) != `{"path":"a"}` {
		t.Fatalf("reassembled call=%+v args=%s", calls[0], calls[0].Args)
	}
}

func TestOpenAIStreamPartialChunks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"cho")
		io.WriteString(w, "ices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	p, _ := New(WithModel("m"), WithBaseURL(srv.URL), WithStreaming(true))
	var texts int
	err := p.Stream(context.Background(), &core.Request{}, func(ev core.Event) error {
		if ev.Type == core.EventTextDelta {
			texts++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if texts != 1 {
		t.Fatalf("texts=%d", texts)
	}
}

func TestOpenAIStatusError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		io.WriteString(w, "unauthorized")
	}))
	defer srv.Close()
	p, _ := New(WithModel("m"), WithBaseURL(srv.URL))
	_, err := p.Complete(context.Background(), &core.Request{})
	var se *provider.StatusError
	if !errors.As(err, &se) || se.StatusCode != 401 {
		t.Fatalf("err=%v", err)
	}
	if provider.IsRetryable(err) {
		t.Fatal("401 must not be retryable")
	}
}

func TestOpenAIRequired(t *testing.T) {
	if _, err := New(WithModel("m")); err == nil {
		t.Fatal("WithBaseURL required")
	}
	if _, err := New(WithBaseURL("http://x")); err == nil {
		t.Fatal("WithModel required")
	}
}

func TestOpenAICompleteUsageSemantics(t *testing.T) {
	cases := []struct {
		name string
		body string
		ok   bool
		want int
	}{
		{"nonzero", `{"choices":[{"message":{"content":"x"}}],"usage":{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3}}`, true, 3},
		{"zero", `{"choices":[{"message":{"content":"x"}}],"usage":{"prompt_tokens":0,"completion_tokens":0,"total_tokens":0}}`, true, 0},
		{"unknown", `{"choices":[{"message":{"content":"x"}}]}`, false, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, c.body) }))
			defer srv.Close()
			p, _ := New(WithModel("m"), WithBaseURL(srv.URL))
			resp, err := p.Complete(context.Background(), &core.Request{})
			if err != nil {
				t.Fatal(err)
			}
			if (resp.Usage != nil) != c.ok {
				t.Fatalf("usage nil-ness=%v ok=%v", resp.Usage, c.ok)
			}
			if c.ok && resp.Usage.TotalTokens != c.want {
				t.Fatalf("total=%d want %d", resp.Usage.TotalTokens, c.want)
			}
		})
	}
}
