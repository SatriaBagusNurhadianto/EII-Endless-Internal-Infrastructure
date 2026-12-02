// Command ollama runs a prompt against a local Ollama server. Skips cleanly
// without configuration.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider/ollama"
)

func main() {
	baseURL := os.Getenv("OLLAMA_BASE_URL")
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	model := os.Getenv("OLLAMA_MODEL")
	if model == "" {
		fmt.Println("OLLAMA_MODEL not set; skipping (set OLLAMA_MODEL and OLLAMA_BASE_URL to run).")
		return
	}

	prov, err := ollama.New(ollama.WithModel(model), ollama.WithBaseURL(baseURL))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	agent, err := eii.NewAgent(
		eii.WithProvider(prov),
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

	res, err := agent.Run(context.Background(), "Say hello in one short sentence.")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println()
	fmt.Println(res.Text)
}
