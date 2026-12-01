package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
)

// Tool is an executable capability advertised to the provider.
type Tool interface {
	Spec() core.ToolSpec
	Execute(ctx context.Context, args json.RawMessage) (string, error)
}

// ErrToolNotFound is returned when a tool name is not registered.
var ErrToolNotFound = errors.New("tool: not found")

// ToolError wraps a tool execution error (including a recovered panic).
type ToolError struct {
	Name string
	Err  error
}

// Error implements error.
func (e *ToolError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("tool %s: %v", e.Name, e.Err)
	}
	return fmt.Sprintf("tool %s: error", e.Name)
}

// Unwrap returns the underlying error.
func (e *ToolError) Unwrap() error { return e.Err }

// NewTool builds a Tool from a typed Go function. T may be any
// JSON-marshalable struct; JSON Schema is derived from T via reflection.
// It panics if the schema cannot be built for T (a construction-time error).
func NewTool[T any](name, description string, fn func(context.Context, T) (string, error)) Tool {
	params, err := buildSchema(reflectTypeOf[T]())
	if err != nil {
		panic("tool: NewTool: " + err.Error())
	}
	return &typedTool[T]{
		spec:     core.ToolSpec{Name: name, Description: description, Parameters: params},
		fn:       fn,
		required: requiredKeys(params),
	}
}

// NewRawTool builds a Tool with a caller-supplied JSON Schema (escape hatch).
func NewRawTool(name, description string, params json.RawMessage, fn func(context.Context, json.RawMessage) (string, error)) Tool {
	return &rawTool{spec: core.ToolSpec{Name: name, Description: description, Parameters: params}, fn: fn}
}

func requiredKeys(params json.RawMessage) []string {
	var meta struct {
		Required []string `json:"required"`
	}
	_ = json.Unmarshal(params, &meta)
	return meta.Required
}

func decodeArgs[T any](raw json.RawMessage, required []string) (T, error) {
	var t T
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		trimmed = []byte("{}")
	}
	if !json.Valid(trimmed) {
		return t, errors.New("tool: invalid JSON arguments")
	}
	if len(required) > 0 {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &obj); err != nil {
			return t, err
		}
		for _, k := range required {
			if _, ok := obj[k]; !ok {
				return t, fmt.Errorf("tool: missing required argument %q", k)
			}
		}
	}
	if err := json.Unmarshal(trimmed, &t); err != nil {
		return t, err
	}
	return t, nil
}

type typedTool[T any] struct {
	spec     core.ToolSpec
	fn       func(context.Context, T) (string, error)
	required []string
}

func (t *typedTool[T]) Spec() core.ToolSpec { return t.spec }

func (t *typedTool[T]) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	v, err := decodeArgs[T](args, t.required)
	if err != nil {
		return "", err
	}
	return t.fn(ctx, v)
}

type rawTool struct {
	spec core.ToolSpec
	fn   func(context.Context, json.RawMessage) (string, error)
}

func (t *rawTool) Spec() core.ToolSpec { return t.spec }

func (t *rawTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	return t.fn(ctx, args)
}

// Registry is a concurrency-safe tool store and dispatcher. The lock is held
// only for map access, never across Execute.
type Registry struct {
	mu    sync.RWMutex
	tools map[string]Tool
}

// NewRegistry returns a registry. Duplicate names: first wins.
func NewRegistry(tools ...Tool) *Registry {
	r := &Registry{tools: make(map[string]Tool)}
	for _, t := range tools {
		if t == nil {
			continue
		}
		name := t.Spec().Name
		if name == "" {
			continue
		}
		if _, exists := r.tools[name]; !exists {
			r.tools[name] = t
		}
	}
	return r
}

// Register adds a tool; a duplicate name returns an error.
func (r *Registry) Register(t Tool) error {
	if t == nil {
		return errors.New("tool: nil tool")
	}
	name := t.Spec().Name
	if name == "" {
		return errors.New("tool: empty name")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.tools[name]; exists {
		return fmt.Errorf("tool: %q already registered", name)
	}
	r.tools[name] = t
	return nil
}

// Get returns a tool by name.
func (r *Registry) Get(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	return t, ok
}

// Specs returns all tool specs, sorted by name.
func (r *Registry) Specs() []core.ToolSpec {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.tools))
	for name := range r.tools {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]core.ToolSpec, 0, len(names))
	for _, name := range names {
		out = append(out, r.tools[name].Spec())
	}
	return out
}

// Execute dispatches a call. Unknown tool -> *ToolError wrapping ErrToolNotFound.
// Panics in tool code are recovered into *ToolError. The lock is not held.
func (r *Registry) Execute(ctx context.Context, call core.ToolCall) (out string, err error) {
	t, ok := r.Get(call.Name)
	if !ok {
		return "", &ToolError{Name: call.Name, Err: ErrToolNotFound}
	}
	defer func() {
		if rec := recover(); rec != nil {
			out = ""
			err = &ToolError{Name: call.Name, Err: fmt.Errorf("panic: %v", rec)}
		}
	}()
	out, err = t.Execute(ctx, call.Args)
	if err != nil {
		return "", &ToolError{Name: call.Name, Err: err}
	}
	return out, nil
}
