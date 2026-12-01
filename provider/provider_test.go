package provider

import (
	"context"
	"errors"
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
)

func TestIsRetryable(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"transport", &TransportError{Provider: "p", Err: errors.New("boom")}, true},
		{"status 429", &StatusError{Provider: "p", StatusCode: 429}, true},
		{"status 500", &StatusError{Provider: "p", StatusCode: 500}, true},
		{"status 503", &StatusError{Provider: "p", StatusCode: 503}, true},
		{"status 400", &StatusError{Provider: "p", StatusCode: 400}, false},
		{"status 401", &StatusError{Provider: "p", StatusCode: 401}, false},
		{"canceled", context.Canceled, false},
		{"deadline", context.DeadlineExceeded, false},
		{"plain", errors.New("nope"), false},
		{"nil", nil, false},
	}
	for _, c := range cases {
		if got := IsRetryable(c.err); got != c.want {
			t.Errorf("%s: IsRetryable = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestStatusErrorUnwrap(t *testing.T) {
	base := errors.New("http")
	err := &StatusError{Provider: "ollama", StatusCode: 500, Err: base}
	if !errors.Is(err, base) {
		t.Fatal("StatusError must unwrap")
	}
	if err.Error() == "" {
		t.Fatal("Error() must not be empty")
	}
	if (&StatusError{Provider: "ollama", StatusCode: 400}).Error() == "" {
		t.Fatal("Error() with nil Err must not be empty")
	}
}

var _ Provider = (*fakeProvider)(nil)

type fakeProvider struct{}

func (fakeProvider) Name() string                    { return "fake" }
func (fakeProvider) Capabilities() core.Capabilities { return core.Capabilities{} }
func (fakeProvider) Complete(context.Context, *core.Request) (*core.Response, error) {
	return &core.Response{}, nil
}
