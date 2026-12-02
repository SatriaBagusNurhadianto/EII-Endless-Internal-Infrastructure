package provider

import (
	"errors"
	"testing"
)

func TestTransportErrorErrorAndUnwrap(t *testing.T) {
	base := errors.New("boom")
	e := &TransportError{Provider: "p", Err: base}
	if e.Error() == "" {
		t.Fatal("empty")
	}
	if !errors.Is(e, base) {
		t.Fatal("unwrap")
	}
	if (&TransportError{Provider: "p"}).Error() == "" {
		t.Fatal("nil err empty")
	}
}
