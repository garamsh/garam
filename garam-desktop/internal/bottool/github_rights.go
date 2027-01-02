package bottool

import (
	"context"
	"slices"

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
	markedWrite    = "This turn has read words from outside, so your owner has to confirm this GitHub write, " +
		"and garam cannot ask them that yet. Tell your owner what you would write."
	unnamedWrite = "This automation does not name the tool among those it allows. Tell your owner what " +
		"you would write."
	askedWrite = "Your owner is asked before you use the GitHub connector, and garam cannot yet ask them " +
		"about this write. Tell your owner what you would write."
)

func notWritten(why string) error {
	return errorx.New(errorx.KindPermissionDenied, "Nothing was written. "+why)
}

// mayWriteGitHub is why c's write of the repository is not made, nil for
// one that is, and whether it is made on a narrow mark (ADR-0510). What
// cannot be judged is not made.
func (s *service) mayWriteGitHub(ctx context.Context, c Call, repository string, forced bool) (bool, error) {
	open, err := s.open(ctx, c)
	if err != nil {
		return false, err
	}
	if open {
		return false, notWritten(noSandboxWrite)
	}
	kind, err := s.turnKind(ctx, c)
	if err != nil {
		return false, err
	}
	if why := writeRights[kind]; why != "" {
		return false, notWritten(why)
	}
	if kind == automationTurn {
		// An automation that allows every tool chose none of these.
		named, err := s.namedByAutomation(ctx, c)
		if err != nil {
			return false, err
		}
		if !named {
			return false, notWritten(unnamedWrite)
		}
	}
	if err := s.mayUseGitHub(ctx, c); err != nil {
		return false, err
	}
	// The marks are read last, right before the write.
	said, err := s.messages.TurnBearing(ctx, c.Bot, c.Task)
	if err != nil || !said.Marks.Outside() {
		return false, err
	}
	if !said.Narrow() || forced {
		return false, notWritten(markedWrite)
	}
	// By GitHub's number, which stays with a repository where its name
	// passes to another.
	id, err := s.writes.Identify(ctx, c.Bot, repository)
	if err != nil {
		return false, err
	}
	if id != said.Writers {
		return false, notWritten(markedWrite)
	}
	return true, nil
}

// mayUseGitHub is why c may not write by the connector, nil where it may.
func (s *service) mayUseGitHub(ctx context.Context, c Call) error {
	connector, err := s.writes.Connector(ctx, c.Bot)
	if err != nil {
		return err
	}
	if err := s.messages.UseTool(ctx, c.Bot, connector); err != nil {
		return err
	}
	asks, err := s.connectors.Asks(ctx, connector, c.Bot)
	if err != nil {
		return err
	}
	if asks {
		return notWritten(askedWrite)
	}
	return nil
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
