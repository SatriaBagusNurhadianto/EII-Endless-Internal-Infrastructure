package tool

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
)

type readArgs struct {
	Path string `json:"path" jsonschema:"required"`
}

func TestNewToolTypedExecution(t *testing.T) {
	called := false
	tl := NewTool("read", "read a file", func(_ context.Context, a readArgs) (string, error) {
		called = true
		if a.Path != "a.txt" {
			t.Fatalf("path = %q", a.Path)
		}
		return "ok", nil
	})
	out, err := tl.Execute(context.Background(), json.RawMessage(`{"path":"a.txt"}`))
	if err != nil || out != "ok" || !called {
		t.Fatalf("out=%q err=%v called=%v", out, err, called)
	}
	if tl.Spec().Name != "read" {
		t.Fatalf("spec name = %q", tl.Spec().Name)
	}
}

func TestNewToolMissingRequiredArg(t *testing.T) {
	tl := NewTool("read", "read a file", func(_ context.Context, a readArgs) (string, error) {
		return "ok", nil
	})
	_, err := tl.Execute(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("missing required arg must error")
	}
}

func noopTool(name string) Tool {
	return NewRawTool(name, "", json.RawMessage(`{"type":"object"}`), func(context.Context, json.RawMessage) (string, error) {
		return "", nil
	})
}

func TestRegistryDuplicateAndPanic(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(noopTool("a")); err != nil {
		t.Fatalf("first Register: %v", err)
	}
	if err := r.Register(noopTool("a")); err == nil {
		t.Fatal("duplicate Register must error")
	}

	panicTool := NewRawTool("panic", "", json.RawMessage(`{"type":"object"}`), func(context.Context, json.RawMessage) (string, error) {
		panic("boom")
	})
	if err := r.Register(panicTool); err != nil {
		t.Fatalf("Register panic tool: %v", err)
	}

	_, err := r.Execute(context.Background(), core.ToolCall{Name: "panic"})
	var te *ToolError
	if !errors.As(err, &te) {
		t.Fatalf("panic must be recovered into ToolError, got %v", err)
	}
	if _, err := r.Execute(context.Background(), core.ToolCall{Name: "missing"}); !errors.Is(err, ErrToolNotFound) {
		t.Fatalf("unknown tool err = %v", err)
	}
}

func TestNewRegistryDuplicateFirstWins(t *testing.T) {
	first := NewRawTool("dup", "first", json.RawMessage(`{"type":"object"}`), func(context.Context, json.RawMessage) (string, error) {
		return "first", nil
	})
	second := NewRawTool("dup", "second", json.RawMessage(`{"type":"object"}`), func(context.Context, json.RawMessage) (string, error) {
		return "second", nil
	})
	r := NewRegistry(first, second)
	got, ok := r.Get("dup")
	if !ok {
		t.Fatal("dup not registered")
	}
	if got.Spec().Description != "first" {
		t.Fatalf("NewRegistry must keep the first duplicate, got %q", got.Spec().Description)
	}
}
