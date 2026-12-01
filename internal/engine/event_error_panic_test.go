package engine

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
)

func TestEventErrorHandlerPanicPreservesOriginal(t *testing.T) {
	origErr := errors.New("provider fail")
	p := &fakeProvider{name: "f", errors: []error{origErr}}
	var errEvents int
	e := newPanicEngine(t, p, func(ev core.Event) {
		if ev.Type == core.EventError {
			errEvents++
			panic("error-handler-panic")
		}
	})
	_, err := e.Run(context.Background(), "hi")
	if err == nil {
		t.Fatal("want error")
	}
	if !errors.Is(err, origErr) {
		t.Fatalf("original error must be inspectable via errors.Is, err=%v", err)
	}
	if !strings.Contains(err.Error(), "error-handler-panic") {
		t.Fatalf("handler panic must be inspectable, err=%v", err)
	}
	if errEvents != 1 {
		t.Fatalf("EventError emitted %d times, want 1 (no recursion)", errEvents)
	}
	_ = context.Background()
}
