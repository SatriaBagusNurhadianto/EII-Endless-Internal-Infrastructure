// Package inmemory provides an in-memory Memory.
package inmemory

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/memory"
)

var _ memory.Memory = (*Store)(nil)

// Store is a mutex-guarded in-memory Memory. Items are stored and returned as
// recursive deep copies.
type Store struct {
	mu    sync.Mutex
	items []memory.Item
}

// New returns an empty in-memory Memory.
func New() *Store { return &Store{} }

// Store stores a recursive deep copy of item.
func (s *Store) Store(ctx context.Context, item memory.Item) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items = append(s.items, cloneItem(item))
	return nil
}

// Recall returns matching items ranked by query overlap then recency, limited.
func (s *Store) Recall(ctx context.Context, query string, limit int) ([]memory.Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	q := strings.ToLower(strings.TrimSpace(query))
	qWords := strings.Fields(q)

	type scored struct {
		item  memory.Item
		score int
	}
	var results []scored
	for _, it := range s.items {
		hay := strings.ToLower(it.Content + " " + it.ID + " " + metadataStrings(it.Metadata))
		if q == "" {
			results = append(results, scored{item: cloneItem(it)})
			continue
		}
		score := 0
		for _, w := range qWords {
			if strings.Contains(hay, w) {
				score++
			}
		}
		if score == 0 {
			continue
		}
		results = append(results, scored{item: cloneItem(it), score: score})
	}
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].score != results[j].score {
			return results[i].score > results[j].score
		}
		return results[i].item.CreatedAt.After(results[j].item.CreatedAt)
	})
	out := make([]memory.Item, 0, len(results))
	for _, r := range results {
		out = append(out, r.item)
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func metadataStrings(m map[string]any) string {
	if len(m) == 0 {
		return ""
	}
	var b strings.Builder
	for k, v := range m {
		b.WriteString(k)
		b.WriteByte(' ')
		switch t := v.(type) {
		case string:
			b.WriteString(t)
		case []string:
			b.WriteString(strings.Join(t, " "))
		}
		b.WriteByte(' ')
	}
	return b.String()
}

func cloneItem(it memory.Item) memory.Item {
	out := it
	if it.Metadata == nil {
		out.Metadata = nil
	} else if cp, ok := deepCopy(it.Metadata).(map[string]any); ok {
		out.Metadata = cp
	} else {
		out.Metadata = nil
	}
	return out
}

// deepCopy returns a recursive copy for supported types. Supported: nil, bool,
// integer/float kinds, string, []any, []string, map[string]any, map[string]string,
// []byte, json.RawMessage, time.Time. Unknown types are returned unchanged;
// immutability is not guaranteed for them.
func deepCopy(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case string, bool,
		int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64,
		float32, float64,
		time.Time:
		return v
	case json.RawMessage:
		return json.RawMessage(append([]byte(nil), x...))
	case []byte:
		return append([]byte(nil), x...)
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = deepCopy(x[i])
		}
		return out
	case []string:
		out := make([]string, len(x))
		copy(out, x)
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = deepCopy(val)
		}
		return out
	case map[string]string:
		out := make(map[string]string, len(x))
		for k, val := range x {
			out[k] = val
		}
		return out
	default:
		return v
	}
}
