package claudeadapter

import (
	"cmp"
	"encoding/json"
	"strings"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// toolKinds is what each of Claude Code's own tools does, by its name (interface 2's STEP-1). A tool
// not named here is of the kind other.
var toolKinds = map[string]v1alpha1.ToolKind{
	"Read":         v1alpha1.ToolKindRead,
	"Edit":         v1alpha1.ToolKindEdit,
	"MultiEdit":    v1alpha1.ToolKindEdit,
	"NotebookEdit": v1alpha1.ToolKindEdit,
	"Write":        v1alpha1.ToolKindCreate,
	"Glob":         v1alpha1.ToolKindSearch,
	"Grep":         v1alpha1.ToolKindSearch,
	"Bash":         v1alpha1.ToolKindCommand,
	"WebFetch":     v1alpha1.ToolKindFetch,
	"WebSearch":    v1alpha1.ToolKindWebSearch,
	"Task":         v1alpha1.ToolKindSubagent,
	"Agent":        v1alpha1.ToolKindSubagent,
	"Skill":        v1alpha1.ToolKindSkill,
}

// describe says what a call of one of Claude Code's own tools does: its kind, the phrase the model
// wrote for it, which its Bash and subagent tools take as description, and what it acts on. An input
// that is not the tool's shape says neither.
func describe(call *v1alpha1.ToolCall) {
	call.Kind = cmp.Or(toolKinds[call.Name], v1alpha1.ToolKindOther)
	var args struct {
		Description  string `json:"description"`
		Command      string `json:"command"`
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
		Pattern      string `json:"pattern"`
		URL          string `json:"url"`
		Query        string `json:"query"`
		Skill        string `json:"skill"`
	}
	if json.Unmarshal(call.Input, &args) != nil {
		return
	}
	switch call.Kind {
	case v1alpha1.ToolKindCommand:
		call.Label, call.Subject = args.Description, args.Command
	case v1alpha1.ToolKindSubagent:
		call.Label = args.Description
	case v1alpha1.ToolKindRead, v1alpha1.ToolKindEdit, v1alpha1.ToolKindCreate:
		call.Subject = cmp.Or(args.FilePath, args.NotebookPath)
	case v1alpha1.ToolKindSearch:
		call.Subject = args.Pattern
	case v1alpha1.ToolKindFetch:
		call.Subject = args.URL
	case v1alpha1.ToolKindWebSearch:
		call.Subject = args.Query
	case v1alpha1.ToolKindSkill:
		call.Subject = args.Skill
	}
}

// resultText is the words of a tool_result block's content: the string it is, or its text blocks on
// lines of their own. An image and every other block has none, and a content of another shape is
// none too, so it costs the call's end nothing.
func resultText(content json.RawMessage) string {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return text
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(content, &parts) != nil {
		return ""
	}
	var texts []string
	for _, p := range parts {
		if p.Type == "text" && p.Text != "" {
			texts = append(texts, p.Text)
		}
	}

	return strings.Join(texts, "\n")
}
