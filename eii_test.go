package eii

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/execution"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
)

type fakeProvider struct {
	name      string
	responses []*core.Response
	errors    []error
	calls     int
	mu        sync.Mutex
}

func (f *fakeProvider) Name() string                    { return f.name }
func (f *fakeProvider) Capabilities() core.Capabilities { return core.Capabilities{ToolCalling: true} }
func (f *fakeProvider) Complete(ctx context.Context, req *core.Request) (*core.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	i := f.calls - 1
	if i < len(f.errors) && f.errors[i] != nil {
		return nil, f.errors[i]
	}
	if i < len(f.responses) {
		return f.responses[i], nil
	}
	return &core.Response{Message: core.Message{Role: core.RoleAssistant, Content: "ok"}}, nil
}

func TestNewAgentMinimal(t *testing.T) {
	a, err := NewAgent(WithProvider(&fakeProvider{name: "f"}))
	if err != nil {
		t.Fatal(err)
	}
	if a == nil {
		t.Fatal("nil agent")
	}
}

func TestNewAgentRequiresProvider(t *testing.T) {
	if _, err := NewAgent(); !errors.Is(err, core.ErrNoProvider) {
		t.Fatalf("err=%v, want ErrNoProvider", err)
	}
}

func TestWithProviderNil(t *testing.T) {
	if _, err := NewAgent(WithProvider(nil)); err == nil {
		t.Fatal("nil provider must error")
	}
}

func TestFunctionalOptions(t *testing.T) {
	a, err := NewAgent(
		WithProvider(&fakeProvider{name: "f"}, &fakeProvider{name: "fallback"}),
		WithModel("m"),
		WithMaxTokens(100),
		WithSystemPrompt("sys"),
		WithMemoryLimit(3),
		WithMaxToolResult(10),
		WithExecution(execution.SingleTurn()),
		WithMaxIterations(2),
		WithContextBudget(1000),
		WithRetry(2, time.Millisecond),
		WithToolTimeout(time.Second),
		WithEventHandler(func(core.Event) {}),
	)
	if err != nil {
		t.Fatal(err)
	}
	_ = a
}

func TestOptionValidation(t *testing.T) {
	p := WithProvider(&fakeProvider{name: "f"})
	bad := []Option{WithMaxIterations(0), WithRetry(0, time.Second), WithRetry(1, -time.Second), WithContextBudget(-1), WithExecution(nil), WithCounter(nil)}
	for i, o := range bad {
		if _, err := NewAgent(p, o); err == nil {
			t.Fatalf("option %d must error", i)
		}
	}
}

func TestRunNormal(t *testing.T) {
	a, _ := NewAgent(WithProvider(&fakeProvider{name: "f", responses: []*core.Response{{Message: core.Message{Role: core.RoleAssistant, Content: "done"}}}}))
	res, err := a.Run(context.Background(), "hi")
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "done" {
		t.Fatalf("text=%q", res.Text)
	}
}

func TestRunErrorPropagation(t *testing.T) {
	want := errors.New("provider fail")
	a, _ := NewAgent(WithProvider(&fakeProvider{name: "f", errors: []error{want}}))
	_, err := a.Run(context.Background(), "hi")
	if !errors.Is(err, want) {
		t.Fatalf("err=%v", err)
	}
}

func TestRunCancellation(t *testing.T) {
	a, _ := NewAgent(WithProvider(&fakeProvider{name: "f"}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.Run(ctx, "hi"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
}

func TestRunConcurrentSerialized(t *testing.T) {
	a, _ := NewAgent(WithProvider(&fakeProvider{name: "f"}))
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = a.Run(context.Background(), "hi") }()
	}
	wg.Wait()
}

func TestCloseIdempotent(t *testing.T) {
	a, _ := NewAgent(WithProvider(&fakeProvider{name: "f"}))
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(); err != nil {
		t.Fatalf("repeated Close must be no-op nil, err=%v", err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _ = a.Close() }()
	}
	wg.Wait()
}

func TestRunAfterClose(t *testing.T) {
	a, _ := NewAgent(WithProvider(&fakeProvider{name: "f"}))
	_ = a.Close()
	if _, err := a.Run(context.Background(), "hi"); !errors.Is(err, core.ErrAgentClosed) {
		t.Fatalf("err=%v, want ErrAgentClosed", err)
	}
}

func TestUsagePropagation(t *testing.T) {
	// known nonzero
	a, _ := NewAgent(WithProvider(&fakeProvider{name: "f", responses: []*core.Response{{Message: core.Message{Content: "x"}, Usage: &core.Usage{TotalTokens: 3}}}}))
	res, _ := a.Run(context.Background(), "hi")
	if res.Usage == nil || res.Usage.TotalTokens != 3 {
		t.Fatalf("usage=%+v", res.Usage)
	}
	// unknown
	a2, _ := NewAgent(WithProvider(&fakeProvider{name: "f", responses: []*core.Response{{Message: core.Message{Content: "x"}, Usage: nil}}}))
	res2, _ := a2.Run(context.Background(), "hi")
	if res2.Usage != nil {
		t.Fatalf("unknown usage must be nil, got %+v", res2.Usage)
	}
	// known zero
	a3, _ := NewAgent(WithProvider(&fakeProvider{name: "f", responses: []*core.Response{{Message: core.Message{Content: "x"}, Usage: &core.Usage{}}}}))
	res3, _ := a3.Run(context.Background(), "hi")
	if res3.Usage == nil || res3.Usage.TotalTokens != 0 {
		t.Fatalf("known zero usage=%+v", res3.Usage)
	}
}

var _ provider.Provider = (*fakeProvider)(nil)

type blockingProvider struct {
	started chan struct{}
	release chan struct{}
}

func (b *blockingProvider) Name() string                    { return "blocking" }
func (b *blockingProvider) Capabilities() core.Capabilities { return core.Capabilities{} }
func (b *blockingProvider) Complete(ctx context.Context, req *core.Request) (*core.Response, error) {
	select {
	case <-b.started:
	default:
		close(b.started)
	}
	<-b.release
	return &core.Response{Message: core.Message{Role: core.RoleAssistant, Content: "ok"}}, nil
}

func TestCloseDuringActiveRun(t *testing.T) {
	bp := &blockingProvider{started: make(chan struct{}), release: make(chan struct{})}
	a, _ := NewAgent(WithProvider(bp))
	done := make(chan error, 1)
	go func() { _, err := a.Run(context.Background(), "hi"); done <- err }()
	<-bp.started

	closeDone := make(chan struct{})
	go func() { _ = a.Close(); close(closeDone) }()
	select {
	case <-closeDone:
	case <-time.After(time.Second):
		t.Fatal("Close must not wait for active Run")
	}

	close(bp.release)
	if err := <-done; err != nil {
		t.Fatalf("admitted Run must complete, err=%v", err)
	}
	// Close does not cancel; run already admitted
	_ = a.Close()
}

func TestCloseVsRunAdmissionOrdering(t *testing.T) {
	// Ordering A: Run admitted before Close proceeds.
	bp := &blockingProvider{started: make(chan struct{}), release: make(chan struct{})}
	a, _ := NewAgent(WithProvider(bp))
	done := make(chan error, 1)
	go func() { _, err := a.Run(context.Background(), "hi"); done <- err }()
	<-bp.started
	_ = a.Close() // Close after admission; must not cancel
	close(bp.release)
	if err := <-done; err != nil {
		t.Fatalf("admitted Run must complete, err=%v", err)
	}

	// Ordering B: Run not admitted when closed -> ErrAgentClosed.
	a2, _ := NewAgent(WithProvider(&fakeProvider{name: "f"}))
	_ = a2.Close()
	if _, err := a2.Run(context.Background(), "hi"); !errors.Is(err, core.ErrAgentClosed) {
		t.Fatalf("not-admitted Run after close err=%v, want ErrAgentClosed", err)
	}
}

func TestCloseWhileRunWaitingSemaphore(t *testing.T) {
	bp := &blockingProvider{started: make(chan struct{}), release: make(chan struct{})}
	a, _ := NewAgent(WithProvider(bp))
	// occupy the semaphore
	occupied := make(chan struct{})
	go func() { _, _ = a.Run(context.Background(), "first"); close(occupied) }()
	<-bp.started

	// a second Run waiting on semaphore
	second := make(chan error, 1)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { _, err := a.Run(ctx, "second"); second <- err }()
	time.Sleep(10 * time.Millisecond)
	cancel() // cancel while waiting
	if err := <-second; !errors.Is(err, context.Canceled) {
		t.Fatalf("waiting Run cancellation err=%v", err)
	}
	close(bp.release)
	<-occupied
}

