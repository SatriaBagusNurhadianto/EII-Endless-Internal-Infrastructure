// Package execution holds execution strategies. It depends only on core.
package execution

import (
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
)

// Execution decides whether to loop again. Pending tool calls are always
// executed before Continue is asked, so a strategy cannot leave the transcript
// with an unanswered tool call.
type Execution interface {
	Continue(state core.LoopState) bool
}

// Autonomous continues while tool calls remain and under the iteration cap.
func Autonomous() Execution { return autonomous{} }

type autonomous struct{}

func (autonomous) Continue(s core.LoopState) bool {
	return s.LastToolCalls > 0 && s.Iterations < s.MaxIterations
}

// SingleTurn stops after one iteration (one provider call plus its tool round).
func SingleTurn() Execution { return singleTurn{} }

type singleTurn struct{}

func (singleTurn) Continue(core.LoopState) bool { return false }
