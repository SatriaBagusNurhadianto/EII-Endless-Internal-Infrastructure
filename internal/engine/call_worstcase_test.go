package engine

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
)

func TestCallChainWorstCase(t *testing.T) {
	origSleep := sleep
	sleep = func(context.Context, time.Duration) bool { return true }
	defer func() { sleep = origSleep }()

	retryErr := &provider.TransportError{Err: errors.New("x")}
	a := &fakeProvider{name: "a", errors: []error{retryErr, retryErr, retryErr, retryErr, retryErr, retryErr, retryErr, retryErr}}
	b := &fakeProvider{name: "b", errors: []error{retryErr, retryErr, retryErr, retryErr, retryErr, retryErr, retryErr, retryErr}}
	_, err := call(context.Background(), []provider.Provider{a, b}, core.RetryPolicy{Attempts: 3, Backoff: time.Millisecond}, noopEmit, reqFor)
	if err == nil {
		t.Fatal("want error")
	}
	if a.calls != 3 {
		t.Fatalf("primary calls=%d, want 3", a.calls)
	}
	if b.calls != 3 {
		t.Fatalf("fallback calls=%d, want 3", b.calls)
	}
	if a.calls+b.calls != 6 {
		t.Fatalf("total=%d, want 6 (Attempts x providers, no extra retry)", a.calls+b.calls)
	}
}

func TestFallbackWithoutToolCallingSkippedAfterToolInteraction(t *testing.T) {
	primary := &fakeProvider{name: "p", errors: []error{&provider.TransportError{Err: errors.New("x")}}, caps: core.Capabilities{ToolCalling: true}}
	incompatible := &fakeProvider{name: "no-tools", responses: []*core.Response{{}}, caps: core.Capabilities{ToolCalling: false}}
	compatible := &fakeProvider{name: "tools", responses: []*core.Response{{}}, caps: core.Capabilities{ToolCalling: true}}
	transcriptReq := func(provider.Provider) (*core.Request, error) {
		return &core.Request{Messages: []core.Message{
			{Role: core.RoleAssistant, ToolCalls: []core.ToolCall{{ID: "1", Name: "t"}}},
			{Role: core.RoleTool, Content: "ok", ToolCallID: "1"},
		}}, nil
	}
	_, err := call(context.Background(), []provider.Provider{primary, incompatible, compatible}, core.RetryPolicy{Attempts: 1, Backoff: time.Millisecond}, noopEmit, transcriptReq)
	if err != nil {
		t.Fatal(err)
	}
	if primary.calls != 1 {
		t.Fatalf("primary calls=%d", primary.calls)
	}
	if incompatible.calls != 0 {
		t.Fatalf("incompatible fallback called %d times, want 0", incompatible.calls)
	}
	if compatible.calls != 1 {
		t.Fatalf("compatible fallback called %d, want 1", compatible.calls)
	}
}
