// Package history is the conversation transcript abstraction. It depends only
// on core and the standard library.
package history

import (
	"context"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
)

// History is an append-only, sequential conversation transcript.
type History interface {
	Append(ctx context.Context, msg core.Message) error
	// Messages returns a deep copy; mutating it must not affect the store.
	Messages(ctx context.Context) ([]core.Message, error)
}
