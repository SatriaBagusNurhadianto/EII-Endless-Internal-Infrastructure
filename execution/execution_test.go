package execution

import (
	"testing"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
)

func TestAutonomous(t *testing.T) {
	e := Autonomous()
	cases := []struct {
		state core.LoopState
		want  bool
	}{
		{core.LoopState{Iterations: 1, MaxIterations: 10, LastToolCalls: 1}, true},
		{core.LoopState{Iterations: 10, MaxIterations: 10, LastToolCalls: 1}, false},
		{core.LoopState{Iterations: 1, MaxIterations: 10, LastToolCalls: 0}, false},
	}
	for _, c := range cases {
		if got := e.Continue(c.state); got != c.want {
			t.Errorf("%+v: Continue = %v, want %v", c.state, got, c.want)
		}
	}
}

func TestSingleTurn(t *testing.T) {
	if SingleTurn().Continue(core.LoopState{Iterations: 1, MaxIterations: 10, LastToolCalls: 1}) {
		t.Fatal("SingleTurn must never continue")
	}
}
