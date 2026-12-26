package acpadapter

import (
	"cmp"
	"encoding/json"
	"strings"
)

// protocolVersion is the ACP version the bridge speaks (ADR 0048 decision 2).
const protocolVersion = 1

// The parts of ACP v1 the bridge sends and reads (agentclientprotocol.com, protocol/v1). A member
// the bridge does not read is not named, and the agent's answer may carry more.

type initializeParams struct {
	ProtocolVersion    int                `json:"protocolVersion"`
	ClientCapabilities clientCapabilities `json:"clientCapabilities"`
	ClientInfo         implementation     `json:"clientInfo"`
}

// clientCapabilities advertise neither files nor a terminal, so the agent uses its own tools
// inside the workspace (ADR 0048 decision 4).
type clientCapabilities struct {
	FS       fsCapabilities `json:"fs"`
	Terminal bool           `json:"terminal"`
}

type fsCapabilities struct {
	ReadTextFile  bool `json:"readTextFile"`
	WriteTextFile bool `json:"writeTextFile"`
}

type implementation struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

type initializeResult struct {
	ProtocolVersion   int               `json:"protocolVersion"`
	AgentCapabilities agentCapabilities `json:"agentCapabilities"`
	AgentInfo         *implementation   `json:"agentInfo"`
}

type agentCapabilities struct {
	MCPCapabilities mcpCapabilities `json:"mcpCapabilities"`
	// LoadSession is whether the agent takes session/load, which continues a session it kept.
	LoadSession         bool `json:"loadSession"`
	SessionCapabilities struct {
		// Delete is present where the agent takes session/delete.
		Delete json.RawMessage `json:"delete"`
		// SystemPrompt is present where the agent takes session/new's systemPrompt.
		SystemPrompt json.RawMessage `json:"systemPrompt"`
	} `json:"sessionCapabilities"`
}

type mcpCapabilities struct {
	HTTP bool `json:"http"`
}

type newSessionParams struct {
	Cwd          string        `json:"cwd"`
	MCPServers   []mcpServer   `json:"mcpServers"`
	SystemPrompt *systemPrompt `json:"systemPrompt,omitempty"`
}

type loadSessionParams struct {
	SessionID  string      `json:"sessionId"`
	Cwd        string      `json:"cwd"`
	MCPServers []mcpServer `json:"mcpServers"`
}

type deleteSessionParams struct {
	SessionID string `json:"sessionId"`
}

// mcpServer is an HTTP entry of session/new's mcpServers. Its headers are always empty: the URL is
// a loopback proxy that adds the token itself (ADR 0048 decision 4).
type mcpServer struct {
	Type    string   `json:"type"`
	Name    string   `json:"name"`
	URL     string   `json:"url"`
	Headers []header `json:"headers"`
}

type header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type systemPrompt struct {
	Mode    string         `json:"mode"`
	Content []contentBlock `json:"content"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

type newSessionResult struct {
	SessionID     string         `json:"sessionId"`
	ConfigOptions []configOption `json:"configOptions"`
}

// configOption is one of a session's settings; the bridge sets the one of category model.
type configOption struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	// CurrentValue is the option's value when the session starts: for the model option, the agent's
	// own default.
	CurrentValue string `json:"currentValue,omitempty"`
}

type setConfigOptionParams struct {
	SessionID string `json:"sessionId"`
	ConfigID  string `json:"configId"`
	Value     string `json:"value"`
}

type promptParams struct {
	SessionID string         `json:"sessionId"`
	Prompt    []contentBlock `json:"prompt"`
}

type promptResult struct {
	StopReason string `json:"stopReason"`
}

type cancelParams struct {
	SessionID string `json:"sessionId"`
}

type sessionNotification struct {
	SessionID string        `json:"sessionId"`
	Update    sessionUpdate `json:"update"`
}

// sessionUpdate is the members of the updates the bridge reports: agent_message_chunk's content,
// and tool_call's and tool_call_update's.
type sessionUpdate struct {
	SessionUpdate string          `json:"sessionUpdate"`
	Content       json.RawMessage `json:"content"`
	ToolCallID    string          `json:"toolCallId"`
	Title         string          `json:"title"`
	Name          string          `json:"name"`
	Status        string          `json:"status"`
	RawInput      json.RawMessage `json:"rawInput"`
	RawOutput     rawOutput       `json:"rawOutput"`
	Locations     []struct {
		Path string `json:"path"`
	} `json:"locations"`
	// Meta is the agent's own, of which codex-acp's mark of an MCP server's call, and its command's
	// output and exit code, are read.
	Meta struct {
		IsMCPToolCall       bool `json:"is_mcp_tool_call"`
		TerminalOutputDelta struct {
			Data string `json:"data"`
		} `json:"terminal_output_delta"`
		TerminalExit struct {
			ExitCode *int `json:"exit_code"`
		} `json:"terminal_exit"`
	} `json:"_meta"`
}

// rawOutput is what the agents' own answers of a call say: codex-acp's of an MCP server's call, with
// its result or error, and of a command, with its exit code, and opencode's, with its output and its
// metadata's exit code. An answer of another shape says none of them.
type rawOutput struct {
	Plain  string
	Output string `json:"output"`
	Error  json.RawMessage
	Result struct {
		Content []contentBlock `json:"content"`
		IsError bool           `json:"isError"`
	} `json:"result"`
	ExitCode *int `json:"exit_code"`
	Metadata struct {
		Exit *int `json:"exit"`
	} `json:"metadata"`
}

// UnmarshalJSON reads what it can, and a member of another type leaves only itself out.
func (r *rawOutput) UnmarshalJSON(data []byte) error {
	if json.Unmarshal(data, &r.Plain) == nil {
		return nil
	}
	type members rawOutput
	_ = json.Unmarshal(data, (*members)(r))

	return nil
}

func (r rawOutput) exit() *int { return cmp.Or(r.ExitCode, r.Metadata.Exit) }

func (r rawOutput) text() string {
	var failure string
	if json.Unmarshal(r.Error, &failure) != nil && string(r.Error) != "null" {
		failure = string(r.Error)
	}
	var result strings.Builder
	for _, block := range r.Result.Content {
		result.WriteString(block.Text)
	}

	return cmp.Or(r.Plain, r.Output, result.String(), failure)
}

type permissionParams struct {
	SessionID string             `json:"sessionId"`
	Options   []permissionOption `json:"options"`
}

type permissionOption struct {
	OptionID string `json:"optionId"`
	Kind     string `json:"kind"`
}

type permissionResult struct {
	Outcome permissionOutcome `json:"outcome"`
}

type permissionOutcome struct {
	Outcome  string `json:"outcome"`
	OptionID string `json:"optionId,omitempty"`
}

// The update kinds the bridge reports.
const (
	updateMessageChunk   = "agent_message_chunk"
	updateToolCall       = "tool_call"
	updateToolCallUpdate = "tool_call_update"
)

// The ends of a tool call.
const (
	toolPending   = "pending"
	toolCompleted = "completed"
	toolFailed    = "failed"
)
