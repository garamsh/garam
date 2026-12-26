// Package harnesscontext names what a place tells a workspace's harness adapter about how much the
// harness sends its model with each request (bot ADR 0111).
package harnesscontext

import (
	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
)

// Harness is the harness of the Bots whose adapter reads Variable, and whose workspaces alone are
// given it.
const Harness = "claude-code"

// AlwaysLoaded are garam's tools a harness that searches for its tools is sent with every request all
// the same: what reads and answers a message, mail or Cowork node, what asks a person to choose, what
// ends a task and what names the work in hand.
var AlwaysLoaded = []string{
	hubtool.ListInbox, hubtool.ReadMail, hubtool.SendChat, hubtool.SendMail, hubtool.ReadNode,
	tasktool.FinishTask, hubtool.NameWork, hubtool.AskInChat,
}

// Variable is the environment variable a place sets on its workspaces. A cluster's connector sets it
// and a PC's daemon does not, so a PC's Bot runs as its harness does by itself.
const Variable = "GARAM_BOT_HARNESS_CONTEXT"

// The values of Variable, and Full, which is set as no variable at all.
const (
	// Search is the harness's short prompt, no bundled skills and no git instructions, with tool
	// search, which has a tool server's tool sent once the model asks for it by name.
	Search = "search"
	// Upfront is Search without tool search, for a model route that does not take it.
	Upfront = "upfront"
	// Full is the harness as it is by itself.
	Full = "full"
)
