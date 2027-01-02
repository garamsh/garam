package automation

import (
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
)

// Outputs are the results an automation's task can be allowed, each
// the hub's tools that make it: those every place serves, and after
// them those the desktop alone does.
var Outputs = withOwn(hubtool.AllowOutputs, map[string][]string{
	"document": {
		bottool.CreateDocument, bottool.ChangeDocument, bottool.SuggestChange, bottool.DecideSuggestion,
		bottool.WriteDraft, bottool.DecideDraft, bottool.UndoVersion,
	},
})

// withOwn is outputs with the tools own adds to each.
func withOwn(outputs, own map[string][]string) map[string][]string {
	all := make(map[string][]string, len(outputs))
	for output, tools := range outputs {
		all[output] = slices.Concat(tools, own[output])
	}
	return all
}

// Allow is what the task an automation's firing gives may call: the
// tools it names, by the names the bot's model reads, and the tools of
// each output it names. An empty list allows nothing. All allows every
// tool; only an automation converted from before keeps it, as what it
// did then (ADR-0320).
type Allow struct {
	Tools   []string `json:"tools"`
	Outputs []string `json:"outputs"`
	All     bool     `json:"all,omitempty"`
}

// Permits says whether a allows the tool named tool.
func (a Allow) Permits(tool string) bool {
	if a.All || slices.Contains(a.Tools, tool) {
		return true
	}
	for _, o := range a.Outputs {
		if slices.Contains(Outputs[o], tool) {
			return true
		}
	}
	return false
}

// Names says whether a names the tool, which All does not.
func (a Allow) Names(tool string) bool { return slices.Contains(a.Tools, tool) }

// PermitsConnector says whether a allows a tool of the connector id.
func (a Allow) PermitsConnector(id string) bool {
	return a.All || slices.ContainsFunc(a.Tools, func(t string) bool { return strings.HasPrefix(t, id+"__") })
}

// normalized answers a with its lists without blanks, each once, or
// ErrAllow for an output it does not know.
func (a Allow) normalized() (Allow, error) {
	a.Tools = slices.Compact(slices.Sorted(slices.Values(words(a.Tools))))
	a.Outputs = slices.Compact(slices.Sorted(slices.Values(words(a.Outputs))))
	for _, o := range a.Outputs {
		if _, ok := Outputs[o]; !ok {
			return Allow{}, ErrAllow
		}
	}
	return a, nil
}
