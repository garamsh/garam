package bot

import (
	"slices"
	"strings"
	"unicode"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// runItem is one worker or subagent the harness of the current task runs, which the adapter named
// (interface 2's SUB-1), as the host reports it (interface 9's ITEM-2).
type runItem struct {
	// call is the ID of the tool call that started it, and id the host's identifier of it, the same to each
	// Driver that reads the call.
	call, id, summary string
	steps             []string
}

// itemPrefix opens the summary of an item, which names the subagent and never its prompt.
const itemPrefix = "Subagent "

// trackItem reports what event, one of the current run's, tells of its items: a subagent's start, a
// step of a subagent, or its end.
func (d *Driver) trackItem(event agent.Event) {
	switch {
	case event.Type == agent.EventToolCall && event.Call != nil && event.Call.Agent != "":
		it := &runItem{call: event.Call.ID, id: itemID(d.run, event.Call.ID), summary: itemSummary(event.Call.Agent)}
		d.items = append(d.items, it)
		d.cfg.Tasks.Item(it.id, it.summary, "", nil)
	case event.Type == agent.EventToolCall && event.Call != nil && d.item(event.Parent) >= 0:
		it := d.items[d.item(event.Parent)]
		it.steps = append(it.steps, stepOf(event.Call))
		if extra := len(it.steps) - daemon.MaxItemSteps; extra > 0 {
			it.steps = slices.Delete(it.steps, 0, extra)
		}
		d.cfg.Tasks.Item(it.id, it.summary, "", slices.Clone(it.steps))
	case event.Type == agent.EventToolResult && event.Result != nil && d.item(event.Result.ID) >= 0:
		i := d.item(event.Result.ID)
		it := d.items[i]
		d.items = slices.Delete(d.items, i, i+1)
		outcome := TaskDone
		if event.Result.IsError {
			outcome = TaskFailed
		}
		d.cfg.Tasks.Item(it.id, it.summary, outcome, slices.Clone(it.steps))
	}
}

// endItems reports every item of the current run still running as cancelled, before its task's end
// (interface 9's ITEM-2), oldest first.
func (d *Driver) endItems() {
	for _, it := range d.items {
		d.cfg.Tasks.Item(it.id, it.summary, TaskCancelled, slices.Clone(it.steps))
	}
	d.items = nil
}

// item is the index of the running item the call call started, -1 where none did. An empty call,
// an event of the harness's own, is no item's.
func (d *Driver) item(call string) int {
	if call == "" {
		return -1
	}
	return slices.IndexFunc(d.items, func(it *runItem) bool { return it.call == call })
}

// itemSummary names an item by its subagent's name, one line of at most maxSummary characters.
func itemSummary(agentName string) string {
	return oneLine(itemPrefix+agentName, maxSummary)
}

// stepOf names a step by the tool called, never by its arguments: the server's name before the tool's
// where it is a server's.
func stepOf(call *agent.ToolCall) string {
	name := call.Name
	if call.Tool != "" {
		name = call.Tool + "." + name
	}
	if name == "" {
		name = "tool"
	}
	return oneLine(name, daemon.MaxStep)
}

// oneLine is s with every control and line break a space, cut to most characters.
func oneLine(s string, most int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) {
			return ' '
		}
		return r
	}, s))
	if runes := []rune(s); len(runes) > most {
		s = string(runes[:most])
	}
	return s
}
