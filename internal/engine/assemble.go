package engine

import (
	"fmt"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/memory"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/tool"
)

const defaultReserveTokens = 4096

type assembleRequest struct {
	SystemPrompt string
	Transcript   []core.Message
	MemoryItems  []memory.Item
	Tools        *tool.Registry
	MaxContext   int
	MaxTokens    int
	Budget       int
	Counter      provider.Counter
	ToolCalling  bool
}

// effectiveBudget implements spec §8.4. reserve defaults to 4096; limit =
// MaxContext - reserve; ErrContextOverflow if limit <= 0 when MaxContext > 0;
// a user budget of 0 = auto; otherwise clamped to limit.
func effectiveBudget(maxContext, maxTokens, userBudget int) (int, error) {
	reserve := maxTokens
	if reserve <= 0 {
		reserve = defaultReserveTokens
	}
	limit := 0
	if maxContext > 0 {
		limit = maxContext - reserve
		if limit <= 0 {
			return 0, core.ErrContextOverflow
		}
	}
	budget := userBudget
	if budget <= 0 || (limit > 0 && budget > limit) {
		budget = limit
	}
	return budget, nil
}

// assemble builds a core.Request and truncates at exchange boundaries. The
// system prompt is never dropped or truncated; tool specs are never dropped.
func assemble(req assembleRequest) (*core.Request, bool, error) {
	counter := req.Counter
	if counter == nil {
		counter = provider.HeuristicCounter{}
	}

	budget, err := effectiveBudget(req.MaxContext, req.MaxTokens, req.Budget)
	if err != nil {
		return nil, false, err
	}

	var tools []core.ToolSpec
	if req.ToolCalling && req.Tools != nil {
		tools = req.Tools.Specs()
	}

	transcript := append([]core.Message(nil), req.Transcript...)
	memoryItems := append([]memory.Item(nil), req.MemoryItems...)

	build := func() *core.Request {
		msgs := make([]core.Message, 0, len(transcript)+2)
		if req.SystemPrompt != "" {
			msgs = append(msgs, core.Message{Role: core.RoleSystem, Content: req.SystemPrompt})
		}
		if len(memoryItems) > 0 {
			msgs = append(msgs, core.Message{Role: core.RoleSystem, Content: renderMemory(memoryItems)})
		}
		msgs = append(msgs, transcript...)
		return &core.Request{Messages: msgs, Tools: tools, MaxTokens: req.MaxTokens}
	}

	truncated := false
	if budget > 0 {
		for counter.CountRequest(build()) > budget {
			if len(memoryItems) > 0 {
				memoryItems = memoryItems[1:]
				truncated = true
				continue
			}
			if dropOldestExchange(&transcript) {
				truncated = true
				continue
			}
			if truncateOldest(&transcript) {
				truncated = true
				continue
			}
			break
		}
		if counter.CountRequest(build()) > budget {
			return nil, false, fmt.Errorf("%w: system prompt + tool specs exceed budget", core.ErrContextOverflow)
		}
	}

	return build(), truncated, nil
}

func renderMemory(items []memory.Item) string {
	var b []byte
	for i, it := range items {
		if i > 0 {
			b = append(b, '\n')
		}
		b = append(b, []byte("- "+it.Content)...)
	}
	return "[memory]\n" + string(b)
}

// dropOldestExchange removes the oldest message, preserving tool-call/result
// pairing: an assistant with tool calls is dropped together with its results.
func dropOldestExchange(t *[]core.Message) bool {
	msgs := *t
	if len(msgs) == 0 {
		return false
	}
	n := 1
	if msgs[0].Role == core.RoleAssistant && len(msgs[0].ToolCalls) > 0 {
		n = 1
		for n < len(msgs) && msgs[n].Role == core.RoleTool {
			n++
		}
	}
	*t = msgs[n:]
	return true
}

func truncateOldest(t *[]core.Message) bool {
	msgs := *t
	if len(msgs) == 0 {
		return false
	}
	cur := msgs[0].Content
	if cur == "" {
		return false
	}
	next := truncateUTF8(cur, len(cur)/2)
	if len(next) >= len(cur) {
		next = truncateUTF8(cur, len(cur)-1)
	}
	msgs[0].Content = next
	return true
}
