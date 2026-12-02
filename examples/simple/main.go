// Command simple is an offline example using a scripted fake provider.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/tool"
)

// scriptedProvider answers once, then, after a tool result, answers finally.
type scriptedProvider struct{ calls int }

func (s *scriptedProvider) Name() string                    { return "scripted" }
func (s *scriptedProvider) Capabilities() core.Capabilities { return core.Capabilities{ToolCalling: true} }
func (s *scriptedProvider) Complete(_ context.Context, _ *core.Request) (*core.Response, error) {
	s.calls++
	if s.calls == 1 {
		return &core.Response{Message: core.Message{Role: core.RoleAssistant, ToolCalls: []core.ToolCall{{ID: "1", Name: "get_time", Args: []byte(`{}`)}}}}, nil
	}
	return &core.Response{Message: core.Message{Role: core.RoleAssistant, Content: "The time tool ran."}, Usage: &core.Usage{TotalTokens: 1}}, nil
}

func main() {
	agent, err := eii.NewAgent(
		eii.WithProvider(&scriptedProvider{}),
		eii.WithTools(tool.NewTool("get_time", "Get current time", func(context.Context, struct{}) (string, error) {
			return "12:00", nil
		})),
		eii.WithEventHandler(func(ev core.Event) {
			if ev.Type == core.EventTextDelta {
				fmt.Print(ev.Text)
			}
		}),
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer agent.Close()

	res, err := agent.Run(context.Background(), "What time is it?")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(res.Text)
	if res.Usage != nil {
		fmt.Println("usage total:", res.Usage.TotalTokens)
	} else {
		fmt.Println("usage unknown")
	}
	_ = provider.HeuristicCounter{}
}
