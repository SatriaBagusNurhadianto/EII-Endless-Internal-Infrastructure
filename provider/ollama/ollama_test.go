package ollama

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

func TestOllamaCompleteAndRequestShape(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"message":{"role":"assistant","content":"hi","tool_calls":[{"function":{"name":"read","arguments":{"path":"a"}}}]},"done":true}`)
	}))
	defer srv.Close()

	p, err := New(WithModel("m"), WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := p.Complete(context.Background(), &core.Request{
		Messages: []core.Message{{Role: core.RoleUser, Content: "x"}},
		Tools:    []core.ToolSpec{{Name: "read", Description: "d", Parameters: json.RawMessage(`{"type":"object"}`)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got["stream"] != false {
		t.Fatalf("stream=%v, want false", got["stream"])
	}
	if got["model"] != "m" {
		t.Fatalf("model=%v", got["model"])
	}
	if _, ok := got["tools"]; !ok {
		t.Fatal("tools missing")
	}
	if resp.Message.Content != "hi" || len(resp.Message.ToolCalls) != 1 {
		t.Fatalf("resp=%+v", resp.Message)
	}
	if string(resp.Message.ToolCalls[0].Args) != `{"path":"a"}` {
		t.Fatalf("args=%s", resp.Message.ToolCalls[0].Args)
	}
}

func TestOllamaStreamNDJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		io.WriteString(w, `{"message":{"content":"a"},"done":false}`+"\n"+
			`{"message":{"content":"b"},"done":false}`+"\n"+
			`{"message":{"content":"","tool_calls":[{"function":{"name":"read","arguments":{"path":"a"}}}]},"done":true,"prompt_eval_count":1,"eval_count":2}`+"\n")
	}))
	defer srv.Close()

	p, _ := New(WithModel("m"), WithBaseURL(srv.URL), WithStreaming(true))
	var events []core.Event
	err := p.Stream(context.Background(), &core.Request{}, func(ev core.Event) error { events = append(events, ev); return nil })
	if err != nil {
		t.Fatal(err)
	}
	var texts, calls, usage int
	for _, ev := range events {
		switch ev.Type {
		case core.EventTextDelta:
			texts++
		case core.EventToolCall:
			calls++
		case core.EventUsage:
			usage++
		}
	}
	if texts != 2 || calls != 1 || usage != 1 {
		t.Fatalf("texts=%d calls=%d usage=%d", texts, calls, usage)
	}
}

func TestOllamaStatusError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		io.WriteString(w, "boom")
	}))
	defer srv.Close()
	p, _ := New(WithModel("m"), WithBaseURL(srv.URL))
	_, err := p.Complete(context.Background(), &core.Request{})
	var se *provider.StatusError
	if !errors.As(err, &se) || se.StatusCode != 500 {
		t.Fatalf("err=%v", err)
	}
}

func TestOllamaTransportError(t *testing.T) {
	p, _ := New(WithModel("m"), WithBaseURL("http://127.0.0.1:1"))
	_, err := p.Complete(context.Background(), &core.Request{})
	var te *provider.TransportError
	if !errors.As(err, &te) {
		t.Fatalf("err=%v", err)
	}
	if !provider.IsRetryable(err) {
		t.Fatal("transport must be retryable")
	}
}

func TestOllamaModelRequired(t *testing.T) {
	if _, err := New(); err == nil {
		t.Fatal("WithModel required")
	}
}

func TestOllamaCompleteUsageSemantics(t *testing.T) {
	cases := []struct {
		name string
		body string
		ok   bool
		want int
	}{
		{"nonzero", `{"message":{"content":"x"},"done":true,"prompt_eval_count":1,"eval_count":2}`, true, 3},
		{"zero", `{"message":{"content":"x"},"done":true,"prompt_eval_count":0,"eval_count":0}`, true, 0},
		{"unknown", `{"message":{"content":"x"},"done":true}`, false, 0},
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
