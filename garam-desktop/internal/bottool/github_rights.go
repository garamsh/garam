package bottool

import (
	"context"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/githubread"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// turnKind is who a turn works for, as far as a write of GitHub's goes
// (ADR-0506 decision 5).
type turnKind int

const (
	// otherTurn is every turn that is none of the rest, work that others
	// asked for among them.
	otherTurn turnKind = iota
	ownersTurn
	automationTurn
	ownBotsTurn
	wokenTurn
	workerTurn
	// overTurn is a call whose turn the bot no longer has in hand.
	overTurn
)

// writeRights is the one table of which turns write GitHub: empty lets
// the write on to the checks that follow, and else it is why not, in
// words the bot may give its owner.
var writeRights = map[turnKind]string{
	ownersTurn: "",
	// Only an automation that names the tool goes on (mayWriteGitHub).
	automationTurn: "",
	ownBotsTurn: "garam does not yet write GitHub from a turn that another bot of your owner's started. " +
		"Send your owner a message that says what you would write.",
	wokenTurn: "garam does not yet write GitHub from a turn that a wait, a worker or a notice started. " +
		"Send your owner a message that says what you would write.",
	// No call of a worker's reaches these tools yet.
	workerTurn: "A worker does not write GitHub. Ask your lead to make the write.",
	otherTurn: "garam writes GitHub only for your owner's chat and an automation of your owner's. " +
		"Tell your owner what you would write.",
	overTurn: "The turn this call was made in is over, so nothing is written for it.",
}

const (
	noSandboxWrite = "A bot with no sandbox does not write GitHub. Tell your owner what you would write."
	switchedOff    = "Your owner has not turned this kind of write on for the repository. Tell your owner " +
		"what you would write."
	unnamedWrite = "This automation does not name the tool among those it allows. Tell your owner what " +
		"you would write."
	// onlyChat follows why the owner is asked, in a turn that cannot.
	onlyChat = " Only a turn of your owner's chat can ask them. Tell your owner what you would write."

	marked          = "This turn has read words from outside."
	askedFirstWrite = "Your owner is asked before you use the GitHub connector."
)

func notWritten(why string) error {
	return errorx.New(errorx.KindPermissionDenied, "Nothing was written. "+why)
}

// leave is how a write may be made.
type leave struct {
	// narrow is GitHub's number of the repository of a write made on a
	// narrow mark (ADR-0510), else zero.
	narrow int64
	// asks is why the owner is asked first, empty where nothing asks.
	asks string
}

// heavySwitch answers the switch of the repository that the tool name is
// of, and whether its write is a heavy one.
func heavySwitch(name string, on githubread.Switches) (bool, bool) {
	switch name {
	case MergePullRequest, ApprovePullRequest:
		return on.Merge, true
	case StartWorkflow:
		return on.Workflows, true
	case PublishRelease:
		return on.Releases, true
	}
	return false, false
}

// mayWriteGitHub is how c's write is made, and why it is not where it is
// not. What cannot be judged is not made.
func (s *service) mayWriteGitHub(ctx context.Context, c Call, a githubArguments) (leave, error) {
	open, err := s.open(ctx, c)
	if err != nil {
		return leave{}, err
	}
	if open {
		return leave{}, notWritten(noSandboxWrite)
	}
	kind, err := s.turnKind(ctx, c)
	if err != nil {
		return leave{}, err
	}
	if why := writeRights[kind]; why != "" {
		return leave{}, notWritten(why)
	}
	_, heavy := heavySwitch(c.Name, githubread.Switches{})
	if kind == automationTurn {
		// An automation that allows every tool chose none of these.
		named, err := s.namedByAutomation(ctx, c)
		if err != nil {
			return leave{}, err
		}
		if !named {
			return leave{}, notWritten(unnamedWrite)
		}
		// Nobody watches it, so a heavy write takes the switch too.
		if heavy {
			on, err := s.writes.Switches(ctx, c.Bot, a.Repository)
			if err != nil {
				return leave{}, err
			}
			if on, _ := heavySwitch(c.Name, on); !on {
				return leave{}, notWritten(switchedOff)
			}
		}
	}
	// asked answers the card of a turn that can ask, else the refusal.
	asked := func(why string) (leave, error) {
		if kind != ownersTurn {
			return leave{}, notWritten(why + onlyChat)
		}
		return leave{asks: why}, nil
	}
	asks, err := s.asksToWrite(ctx, c)
	if err != nil {
		return leave{}, err
	}
	if asks {
		return asked(askedFirstWrite)
	}
	// The bot may not have been shown what objects to a merge.
	if c.Name == MergePullRequest && a.How != githubread.Dequeue {
		why, err := s.writes.Unseen(ctx, c.Bot, a.Repository, a.Number)
		if err != nil {
			return leave{}, err
		}
		if why != "" {
			return asked(why)
		}
	}
	// The marks are read last, right before the write.
	said, err := s.messages.TurnBearing(ctx, c.Bot, c.Task)
	if err != nil || !said.Marks.Outside() {
		return leave{}, err
	}
	// A narrow mark carries an ordinary write and no force.
	if heavy || !said.Narrow() || a.Replaces != "" {
		return asked(marked)
	}
	// By GitHub's number, which stays with a repository where its name
	// passes to another.
	id, err := s.writes.Identify(ctx, c.Bot, a.Repository)
	if err != nil {
		return leave{}, err
	}
	if id != said.Writers {
		return asked(marked)
	}
	return leave{narrow: id}, nil
}

// asksToWrite says whether the owner is asked before c's bot uses the
// connector, and refuses a bot that may not use it.
func (s *service) asksToWrite(ctx context.Context, c Call) (bool, error) {
	connector, err := s.writes.Connector(ctx, c.Bot)
	if err != nil {
		return false, err
	}
	if err := s.messages.UseTool(ctx, c.Bot, connector); err != nil {
		return false, err
	}
	return s.connectors.Asks(ctx, connector, c.Bot)
}

// namedByAutomation says whether the automation of c's task names c's tool.
func (s *service) namedByAutomation(ctx context.Context, c Call) (bool, error) {
	if s.automations == nil {
		return false, nil
	}
	return s.automations.Names(ctx, c.Task, c.Name)
}

// turnKind answers who c's turn works for, by the message it handles.
func (s *service) turnKind(ctx context.Context, c Call) (turnKind, error) {
	woken, err := s.messages.Woken(ctx, c.Bot, c.Task)
	if err != nil {
		return otherTurn, err
	}
	// Work that was given to the bot is work that others asked for.
	given, err := s.messages.GivenWork(ctx, c.Bot, c.Task)
	if err != nil || given {
		return otherTurn, err
	}
	m, ok, err := s.messages.InHandOf(ctx, c.Bot)
	if err != nil || !ok || c.Task == "" {
		return otherTurn, err
	}
	if m.ID != c.Task {
		return overTurn, nil
	}
	switch {
	// Pressed again over given work, it asks what others asked.
	case m.OfGiven:
		return otherTurn, nil
	// A task's result is a worker's or another bot's coming back.
	case woken || m.Wake || m.Result:
		return wokenTurn, nil
	// What an organization's work or a request from outside began.
	case m.ForOrganization || m.Standing != "" || m.Outside != "":
		return otherTurn, nil
	case m.Automation != "":
		return automationTurn, nil
	case m.Kind != message.KindChat:
		return otherTurn, nil
	case m.Sender == participant.OwnerID:
		// What the hub sends as the owner, a meeting's start among it, is
		// not the owner's words.
		if m.Own {
			return ownersTurn, nil
		}
		return otherTurn, nil
	}
	all, err := s.participants.List(ctx)
	if err != nil {
		return otherTurn, err
	}
	if !slices.ContainsFunc(all, func(p participant.Participant) bool {
		return p.ID == m.Sender && p.Kind == participant.KindBot
	}) {
		return otherTurn, nil
	}
	// A bot of an organization's passes on what its members ask.
	limited, err := s.isRestricted(ctx, m.Sender)
	if err != nil || limited {
		return otherTurn, err
	}
	return ownBotsTurn, nil
}
