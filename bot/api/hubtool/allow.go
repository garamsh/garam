package hubtool

import (
	"slices"

	"github.com/garamsh/garam/bot/api/tasktool"
)

// AllowOutputs are the results that an automation's maker may let its work make (garam root ADR-0320 decision 6),
// each every tool of this package and of tasktool that makes it. A place that serves more tools adds its own.
var AllowOutputs = map[string][]string{
	"chat": {SendChat, PostInRoom},
	"mail": {SendMail},
	"document": {
		CreatePage, EditNode, WriteMeetingNotes, ListComments, CommentOnPage, ResolveConversation,
	},
	// The reads are among them: a write to a task names what was read.
	"todo": {
		ScheduleMeeting, tasktool.ListTasks, tasktool.ReadTask, tasktool.GiveTask, tasktool.TakeTask,
		tasktool.UpdateTask, tasktool.AskAboutTask, tasktool.AnswerTask, tasktool.ReturnTask, tasktool.FinishTask,
		tasktool.CommentOnTask,
	},
}

// Allow is what work that an automation began may use: the tools it names, by the names a bot's model reads, and
// those of each output it names. An empty one allows nothing, as an output that is not known does.
type Allow struct {
	Tools   []string `json:"tools"`
	Outputs []string `json:"outputs"`
}

// Permits says whether a allows the tool named tool.
func (a Allow) Permits(tool string) bool {
	return slices.Contains(a.Tools, tool) ||
		slices.ContainsFunc(a.Outputs, func(output string) bool { return slices.Contains(AllowOutputs[output], tool) })
}

// NotAllowed is what a bot is told of a call of tool that the automation does not allow.
func NotAllowed(tool string) string {
	return tool + " is not on the allow list of the automation that gave this task."
}
