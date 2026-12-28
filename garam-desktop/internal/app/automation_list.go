package app

import (
	"context"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/githubwait"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// The kinds of a row of the one list of what starts a bot by itself.
const (
	RowTime    = "time"
	RowRequest = "request"
	RowGitHub  = "github"
	RowMessage = "message"
	RowWait    = "wait"
)

// The states of a row.
const (
	// StateOn starts as its rule says, StateWaiting waits for one thing
	// and ends.
	StateOn      = "on"
	StateWaiting = "waiting"
	StateOff     = "off"
	// StateHeld is on and starts nothing until something is mended.
	StateHeld = "held"
	// StateFailed is why the last start failed, or why there was none.
	StateFailed = "failed"
	// StateDone is a one-time automation that has started.
	StateDone = "done"
	// StateStopped is one the owner's stop switch holds.
	StateStopped = "stopped"
)

// AutomationRow is one line of the list: an automation, the messages
// that wake a bot, or a wait a bot made. They are kept apart and put
// together here as they are read (ADR-0474).
type AutomationRow struct {
	Kind  string `json:"kind"`
	Bot   string `json:"bot"`
	State string `json:"state"`
	// Automation is that of a row of the kinds time, request and github.
	// When it runs next, what it does and why it failed are in it.
	Automation *automation.Resource `json:"automation,omitempty"`
	// Wait is that of a row of the kind wait.
	Wait *message.Wait `json:"wait,omitempty"`
}

// AutomationTool is a tool of a bot that an automation may allow by
// name.
type AutomationTool struct {
	// Name is what the allow list holds, and Connector the connector the
	// tool is of, empty for one of garam's.
	Name        string `json:"name"`
	Connector   string `json:"connector,omitempty"`
	Description string `json:"description"`
}

// AutomationBots is what the list reads of bots' messages and waits.
// message.Service is it.
type AutomationBots interface {
	StopSwitch(ctx context.Context) (message.StopSwitch, error)
	CanWake(ctx context.Context, bot string) (bool, error)
	WakesFromBots(ctx context.Context, bot string) (bool, error)
	HeldWaits(ctx context.Context) ([]message.Wait, error)
	DropWait(ctx context.Context, bot, id string) error
}

// ToolLister is the tools the hub serves each bot. bottool.Service is
// it.
type ToolLister interface {
	Lists(ctx context.Context) (bottool.Lists, error)
}

// GitHubLists is what the owner picks a repository or a pull request
// from, read as a wait is. githubwait.Service is it.
type GitHubLists interface {
	Repositories(ctx context.Context, bot string) ([]string, error)
	PullRequests(ctx context.Context, bot, repository string) ([]githubwait.PullRequest, error)
}

// AutomationListService is the one list of what starts the owner's bots
// by themselves, and what the form of an automation picks from. It is
// the owner's alone: no tool of a bot reaches it, and it saves nothing
// but that a wait is dropped.
type AutomationListService struct {
	automations  automation.Service
	bots         AutomationBots
	participants interface {
		List(ctx context.Context) ([]participant.Participant, error)
	}
	tools  ToolLister
	github GitHubLists
}

// NewAutomationListService returns the service over its parts.
func NewAutomationListService(hub Hub) *AutomationListService {
	return &AutomationListService{
		automations: hub.Automations, bots: hub.Messages, participants: hub.Participants,
		tools: hub.Lister, github: hub.GitHubWaits,
	}
}

// AutomationRows lists the automations, then each bot's new messages,
// then the waits bots hold.
func (s *AutomationListService) AutomationRows(ctx context.Context) ([]AutomationRow, error) {
	stop, err := s.bots.StopSwitch(ctx)
	if err != nil {
		return nil, err
	}
	automations, err := s.automations.List(ctx)
	if err != nil {
		return nil, err
	}
	waits, err := s.bots.HeldWaits(ctx)
	if err != nil {
		return nil, err
	}
	all, err := s.participants.List(ctx)
	if err != nil {
		return nil, err
	}
	// The switch holds what is on: one turned off stays off.
	held := func(state string, on bool) string {
		if stop.On && on && state != StateOff {
			return StateStopped
		}
		return state
	}
	rows := []AutomationRow{}
	for _, r := range automations {
		rows = append(rows, AutomationRow{
			Kind: rowKind(r), Bot: r.Spec.Bot, State: held(rowState(r), r.Spec.On),
			Automation: &r,
		})
	}
	for _, p := range all {
		if p.Kind != participant.KindBot {
			continue
		}
		state, err := s.messageState(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		rows = append(rows, AutomationRow{Kind: RowMessage, Bot: p.ID, State: held(state, true)})
	}
	for _, w := range waits {
		rows = append(rows, AutomationRow{Kind: RowWait, Bot: w.Bot, State: held(StateWaiting, true), Wait: &w})
	}
	return rows, nil
}

func rowKind(r automation.Resource) string {
	switch {
	case r.Spec.GitHub != nil:
		return RowGitHub
	case r.Spec.Webhook:
		return RowRequest
	}
	return RowTime
}

func rowState(r automation.Resource) string {
	switch {
	case r.Status.Error != "":
		return StateFailed
	case !r.Spec.On && r.Spec.GitHub != nil && r.Status.LastFiredAt != nil:
		return StateDone
	case !r.Spec.On:
		return StateOff
	case r.Status.Held:
		return StateHeld
	case r.Spec.GitHub != nil:
		return StateWaiting
	}
	return StateOn
}

// messageState is off where the owner turned the bot's new messages off,
// and held where no message can wake it on this PC.
func (s *AutomationListService) messageState(ctx context.Context, bot string) (string, error) {
	on, err := s.bots.WakesFromBots(ctx, bot)
	if err != nil || !on {
		return StateOff, err
	}
	may, err := s.bots.CanWake(ctx, bot)
	if err != nil || !may {
		return StateHeld, err
	}
	return StateOn, nil
}

// CancelBotWait drops the wait id of bot.
func (s *AutomationListService) CancelBotWait(ctx context.Context, bot, id string) error {
	return s.bots.DropWait(ctx, bot, id)
}

// AutomationTools lists the tools bot is served that an automation may
// allow one by one: what no output stands for, of garam's and of each
// connector bot is given.
func (s *AutomationListService) AutomationTools(ctx context.Context, bot string) ([]AutomationTool, error) {
	lists, err := s.tools.Lists(ctx)
	if err != nil {
		return nil, err
	}
	all := []AutomationTool{}
	for _, t := range lists.For(bot) {
		// Every automation's task may name its work, and an output's tools
		// are allowed by the output.
		if t.Name == hubtool.NameWork || (automation.Allow{Outputs: []string{
			"chat", "mail", "document", "todo",
		}}).Permits(t.Name) {
			continue
		}
		connector, _, of := strings.Cut(t.Name, bottool.Separator)
		if !of {
			connector = ""
		}
		all = append(all, AutomationTool{Name: t.Name, Connector: connector, Description: t.Description})
	}
	slices.SortFunc(all, func(a, b AutomationTool) int { return strings.Compare(a.Name, b.Name) })
	return all, nil
}

// GitHubRepositories lists the repositories bot's GitHub connector
// reaches, or says why none can be read.
func (s *AutomationListService) GitHubRepositories(ctx context.Context, bot string) ([]string, error) {
	return s.github.Repositories(ctx, bot)
}

// GitHubPullRequests lists the open pull requests of repository.
func (s *AutomationListService) GitHubPullRequests(
	ctx context.Context, bot, repository string,
) ([]githubwait.PullRequest, error) {
	return s.github.PullRequests(ctx, bot, repository)
}
