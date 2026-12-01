package openai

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
		w.Header().Set("Content-Type", "text/event-stream")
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

func TestOpenAIUsageNonzeroZeroUnknown(t *testing.T) {
	nz, ok := hasUsage(streamOnce(t, "data: {\"choices\":[{\"delta\":{}}],\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":2,\"total_tokens\":3}}\n\ndata: [DONE]\n\n"))
	if !ok || nz.TotalTokens != 3 {
		t.Fatalf("nonzero usage=%+v ok=%v", nz, ok)
	}
	zero, ok := hasUsage(streamOnce(t, "data: {\"choices\":[{\"delta\":{}}],\"usage\":{\"prompt_tokens\":0,\"completion_tokens\":0,\"total_tokens\":0}}\n\ndata: [DONE]\n\n"))
	if !ok || zero.PromptTokens != 0 || zero.TotalTokens != 0 {
		t.Fatalf("reported zero usage=%+v ok=%v", zero, ok)
	}
	if _, ok := hasUsage(streamOnce(t, "data: {\"choices\":[{\"delta\":{}}]}\n\ndata: [DONE]\n\n")); ok {
		t.Fatal("usage not reported must not emit EventUsage (unknown != zero)")
	}
}

func TestOpenAIMalformedSSEData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "data: {not json}\n\n"+"data: [DONE]\n\n")
	}))
	defer srv.Close()
	p, _ := New(WithModel("m"), WithBaseURL(srv.URL), WithStreaming(true))
	err := p.Stream(context.Background(), &core.Request{}, func(core.Event) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "malformed SSE") {
		t.Fatalf("malformed SSE data must error, err=%v", err)
	}
	if provider.IsRetryable(err) {
		t.Fatal("malformed SSE must not be retryable transport")
	}
}

func TestOpenAISkipsBlankCommentsAndNonData(t *testing.T) {
	events := streamOnce(t, ": comment\n\n"+"event: message\n"+"data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n"+"data: [DONE]\n\n")
	var texts int
	for _, ev := range events {
		if ev.Type == core.EventTextDelta {
			texts++
		}
	}
	if texts != 1 {
		t.Fatalf("texts=%d, want 1", texts)
	}
}

func TestOpenAIOversizedFrame(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\""+strings.Repeat("x", maxFrame+16)+"\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	p, _ := New(WithModel("m"), WithBaseURL(srv.URL), WithStreaming(true))
	err := p.Stream(context.Background(), &core.Request{}, func(core.Event) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "exceeds max") {
		t.Fatalf("oversized frame must error, err=%v", err)
	}
}
