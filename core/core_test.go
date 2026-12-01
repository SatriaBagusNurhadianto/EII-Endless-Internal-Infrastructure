package core

import (
	"errors"
	"testing"
)

func TestEventTypeValuesAreStable(t *testing.T) {
	cases := map[EventType]string{
		EventRunStarted:       "run_started",
		EventTextDelta:        "text_delta",
		EventToolCall:         "tool_call",
		EventToolStarted:      "tool_started",
		EventToolResult:       "tool_result",
		EventContextTruncated: "context_truncated",
		EventRunCompleted:     "run_completed",
		EventError:            "error",
	}
	for got, want := range cases {
		if string(got) != want {
			t.Fatalf("event %v = %q, want %q", got, string(got), want)
		}
	}
}

func TestSentinelErrorsAreDistinct(t *testing.T) {
	all := []error{ErrStreamAborted, ErrRepeatedToolCall, ErrContextOverflow, ErrNoProvider, ErrAgentClosed}
	for i, a := range all {
		for j, b := range all {
			if i != j && errors.Is(a, b) {
				t.Fatalf("errors %d and %d must differ", i, j)
			}
		}
	}
}
