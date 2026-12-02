package eii

import (
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/core"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/execution"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/history"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/memory"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/provider"
	"github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure/tool"
)

// Type aliases so the common path needs one import.
type (
	Message   = core.Message
	Event     = core.Event
	EventType = core.EventType
	ToolCall  = core.ToolCall

	Request      = core.Request
	Response     = core.Response
	Usage        = core.Usage
	Capabilities = core.Capabilities
	ToolSpec     = core.ToolSpec
	RunResult    = core.RunResult
	LoopState    = core.LoopState
	RetryPolicy  = core.RetryPolicy

	Provider = provider.Provider
	Streamer = provider.Streamer
	Counter  = provider.Counter

	Tool = tool.Tool

	History = history.History

	Memory = memory.Memory
	Item   = memory.Item

	Execution = execution.Execution
)

// Sentinel errors.
var (
	ErrStreamAborted    = core.ErrStreamAborted
	ErrRepeatedToolCall = core.ErrRepeatedToolCall
	ErrContextOverflow  = core.ErrContextOverflow
	ErrNoProvider       = core.ErrNoProvider
	ErrAgentClosed      = core.ErrAgentClosed
)
