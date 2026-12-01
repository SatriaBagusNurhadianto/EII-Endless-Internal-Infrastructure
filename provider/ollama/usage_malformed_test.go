package ollama

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
)

func streamOnce(t *testing.T, body string) []core.Event {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		io.WriteString(w, body)
	}))
	defer srv.Close()
	p, _ := New(WithModel("m"), WithBaseURL(srv.URL), WithStreaming(true))
	var events []core.Event
	if err := p.Stream(context.Background(), &core.Request{}, func(ev core.Event) error { events = append(events, ev); return nil }); err != nil {
		t.Fatal(err)
	}
	return events
}

func hasUsage(events []core.Event) (core.Usage, bool) {
	for _, ev := range events {
		if ev.Type == core.EventUsage && ev.Usage != nil {
			return *ev.Usage, true
		}
	}
	return core.Usage{}, false
}

func TestOllamaUsageNonzeroZeroUnknown(t *testing.T) {
	nz, ok := hasUsage(streamOnce(t, `{"message":{"content":""},"done":true,"prompt_eval_count":1,"eval_count":2}`+"\n"))
	if !ok || nz.PromptTokens != 1 || nz.CompletionTokens != 2 || nz.TotalTokens != 3 {
		t.Fatalf("nonzero usage=%+v ok=%v", nz, ok)
	}
	zero, ok := hasUsage(streamOnce(t, `{"message":{"content":""},"done":true,"prompt_eval_count":0,"eval_count":0}`+"\n"))
	if !ok || zero.PromptTokens != 0 || zero.CompletionTokens != 0 || zero.TotalTokens != 0 {
		t.Fatalf("reported zero usage=%+v ok=%v", zero, ok)
	}
	if _, ok := hasUsage(streamOnce(t, `{"message":{"content":""},"done":true}`+"\n")); ok {
		t.Fatal("usage not reported must not emit EventUsage (unknown != zero)")
	}
}

func TestOllamaMalformedNDJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"message":{"content":"ok"},"done":false}`+"\n"+`{not json}`+"\n")
	}))
	defer srv.Close()
	p, _ := New(WithModel("m"), WithBaseURL(srv.URL), WithStreaming(true))
	err := p.Stream(context.Background(), &core.Request{}, func(core.Event) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "malformed") {
		t.Fatalf("malformed NDJSON must error, err=%v", err)
	}
	if provider.IsRetryable(err) {
		t.Fatal("malformed NDJSON must not be retryable transport")
	}
}

func TestOllamaOversizedFrame(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"message":{"content":"`+strings.Repeat("x", maxFrame+16)+`"},"done":true}`+"\n")
	}))
	defer srv.Close()
	p, _ := New(WithModel("m"), WithBaseURL(srv.URL), WithStreaming(true))
	err := p.Stream(context.Background(), &core.Request{}, func(core.Event) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "exceeds max") {
		t.Fatalf("oversized frame must error, err=%v", err)
	}
}
