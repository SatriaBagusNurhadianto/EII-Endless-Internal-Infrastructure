package engine

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
)

type fakeProvider struct {
	name      string
	responses []*core.Response
	errors    []error
	events    int
	calls     int
	caps      core.Capabilities
}

func (f *fakeProvider) Name() string { return f.name }
func (f *fakeProvider) Capabilities() core.Capabilities {
	if f.caps.Streaming || f.caps.ToolCalling || f.caps.MaxContext != 0 {
		return f.caps
	}
	return core.Capabilities{Streaming: false}
}
func (f *fakeProvider) Complete(context.Context, *core.Request) (*core.Response, error) {
	f.calls++
	i := f.calls - 1
	if i < len(f.errors) && f.errors[i] != nil {
		return nil, f.errors[i]
	}
	if i < len(f.responses) {
		return f.responses[i], nil
	}
	return &core.Response{}, nil
}

func reqFor(provider.Provider) (*core.Request, error) { return &core.Request{}, nil }

func noopEmit(core.Event) error { return nil }

func TestCallRetriesThenSucceeds(t *testing.T) {
	origSleep := sleep
	sleep = func(context.Context, time.Duration) bool { return true }
	defer func() { sleep = origSleep }()

	f := &fakeProvider{errors: []error{&provider.TransportError{Err: errors.New("x")}}, responses: []*core.Response{{}}}
	got, err := call(context.Background(), []provider.Provider{f}, core.RetryPolicy{Attempts: 3, Backoff: time.Millisecond}, noopEmit, reqFor)
	if err != nil || got == nil {
		t.Fatalf("err=%v resp=%v", err, got)
	}
	if f.calls != 2 {
		t.Fatalf("calls = %d, want 2", f.calls)
	}
}

func TestCallFallsBackOnNonRetryable(t *testing.T) {
	a := &fakeProvider{errors: []error{&provider.StatusError{StatusCode: 400}}}
	b := &fakeProvider{responses: []*core.Response{{}}}
	_, err := call(context.Background(), []provider.Provider{a, b}, core.RetryPolicy{Attempts: 2, Backoff: time.Millisecond}, noopEmit, reqFor)
	if err != nil {
		t.Fatal(err)
	}
	if a.calls != 1 || b.calls != 1 {
		t.Fatalf("a=%d b=%d", a.calls, b.calls)
	}
}

func TestCallMaxAttemptsPerProvider(t *testing.T) {
	origSleep := sleep
	sleep = func(context.Context, time.Duration) bool { return true }
	defer func() { sleep = origSleep }()

	a := &fakeProvider{errors: []error{&provider.TransportError{Err: errors.New("x")}, &provider.TransportError{Err: errors.New("x")}, &provider.TransportError{Err: errors.New("x")}, &provider.TransportError{Err: errors.New("x")}}}
	_, err := call(context.Background(), []provider.Provider{a}, core.RetryPolicy{Attempts: 2, Backoff: time.Millisecond}, noopEmit, reqFor)
	if err == nil {
		t.Fatal("want error")
	}
	if a.calls != 2 {
		t.Fatalf("attempts per provider = %d, want 2", a.calls)
	}
}

type streamingProvider struct {
	name      string
	events    []core.Event
	streamErr error
	calls     int
	caps      core.Capabilities
}

func (s *streamingProvider) Name() string { return s.name }
func (s *streamingProvider) Capabilities() core.Capabilities {
	if s.caps.Streaming || s.caps.ToolCalling || s.caps.MaxContext != 0 {
		return s.caps
	}
	return core.Capabilities{Streaming: true}
}
func (s *streamingProvider) Complete(ctx context.Context, req *core.Request) (*core.Response, error) {
	return provider.CompleteFromStream(ctx, s, req)
}
func (s *streamingProvider) Stream(ctx context.Context, _ *core.Request, handle func(core.Event) error) error {
	s.calls++
	for _, ev := range s.events {
		if err := handle(ev); err != nil {
			return err
		}
	}
	return s.streamErr
}

func TestCallDoesNotRetryAfterPartialOutput(t *testing.T) {
	a := &streamingProvider{name: "a", events: []core.Event{{Type: core.EventTextDelta, Text: "x"}}, streamErr: errors.New("mid-stream")}
	b := &fakeProvider{name: "b", responses: []*core.Response{{}}}

	var seen int
	_, err := call(context.Background(), []provider.Provider{a, b}, core.RetryPolicy{Attempts: 3, Backoff: time.Millisecond}, func(core.Event) error { seen++; return nil }, reqFor)
	if err == nil {
		t.Fatal("mid-stream error must propagate")
	}
	if a.calls != 1 {
		t.Fatalf("streaming provider called %d times, want 1", a.calls)
	}
	if b.calls != 0 {
		t.Fatalf("fallback provider called %d times, want 0", b.calls)
	}
	if seen == 0 {
		t.Fatal("consumer must have received at least one event before the error")
	}
}

func TestCallNilResponseIsError(t *testing.T) {
	f := &fakeProvider{responses: []*core.Response{nil}}
	if _, err := call(context.Background(), []provider.Provider{f}, core.RetryPolicy{Attempts: 1}, noopEmit, reqFor); err == nil {
		t.Fatal("(nil, nil) from a provider must surface as an error")
	}
}

func TestCallErrStreamAbortedNotRetried(t *testing.T) {
	a := &streamingProvider{name: "a", streamErr: core.ErrStreamAborted}
	b := &fakeProvider{name: "b", responses: []*core.Response{{}}}
	_, err := call(context.Background(), []provider.Provider{a, b}, core.RetryPolicy{Attempts: 3, Backoff: time.Millisecond}, noopEmit, reqFor)
	if !errors.Is(err, core.ErrStreamAborted) {
		t.Fatalf("err = %v, want ErrStreamAborted", err)
	}
	if b.calls != 0 {
		t.Fatalf("fallback called %d times on consumer abort", b.calls)
	}
}

func TestCallEmitErrorStopsAndNotRetried(t *testing.T) {
	a := &streamingProvider{name: "a", events: []core.Event{{Type: core.EventTextDelta, Text: "x"}, {Type: core.EventTextDelta, Text: "y"}}}
	b := &fakeProvider{name: "b", responses: []*core.Response{{}}}
	want := errors.New("handler")
	_, err := call(context.Background(), []provider.Provider{a, b}, core.RetryPolicy{Attempts: 3, Backoff: time.Millisecond}, func(core.Event) error { return want }, reqFor)
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
	if a.calls != 1 {
		t.Fatalf("calls=%d, no retry on emit error", a.calls)
	}
	if b.calls != 0 {
		t.Fatalf("fallback called on emit error")
	}
}

func TestCallPerProviderCapabilityFallback(t *testing.T) {
	primary := &fakeProvider{name: "p", errors: []error{&provider.TransportError{Err: errors.New("x")}}, caps: core.Capabilities{Streaming: false, ToolCalling: false}}
	fallback := &fakeProvider{name: "f", responses: []*core.Response{{}}, caps: core.Capabilities{Streaming: false, ToolCalling: true}}
	_, err := call(context.Background(), []provider.Provider{primary, fallback}, core.RetryPolicy{Attempts: 1, Backoff: time.Millisecond}, noopEmit, reqFor)
	if err != nil {
		t.Fatal(err)
	}
	if fallback.calls != 1 {
		t.Fatalf("fallback calls=%d", fallback.calls)
	}
}

func TestCallSkipsProviderWhenRequestUnbuildable(t *testing.T) {
	a := &fakeProvider{name: "a"}
	b := &fakeProvider{name: "b", responses: []*core.Response{{}}}
	build := func(p provider.Provider) (*core.Request, error) {
		if p.Name() == "a" {
			return nil, core.ErrContextOverflow
		}
		return &core.Request{}, nil
	}
	_, err := call(context.Background(), []provider.Provider{a, b}, core.RetryPolicy{Attempts: 1}, noopEmit, build)
	if err != nil {
		t.Fatal(err)
	}
	if a.calls != 0 {
		t.Fatalf("skipped provider called %d times", a.calls)
	}
	if b.calls != 1 {
		t.Fatalf("fallback called %d", b.calls)
	}
}
