// Package memory is the long-term memory abstraction, separate from
// conversation history. It depends only on core and the standard library.
package memory

import (
	"context"
	"time"
)

// Item is a long-term memory entry.
type Item struct {
	ID        string
	Content   string
	Metadata  map[string]any // JSON-compatible values; recursively deep-copied
	CreatedAt time.Time
}

// Memory is a relevance-recalled store. The engine only reads; writes are
// application-driven.
type Memory interface {
	Store(ctx context.Context, item Item) error
	Recall(ctx context.Context, query string, limit int) ([]Item, error)
}
