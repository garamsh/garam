// Package bottool owns the tools the hub serves a bot: sending chat and
// mail, reading its inbox, finding whom it can write to, listing,
// reading, creating and changing documents, reading products and moving
// their items along a process, as the registered bot itself (ADR-0219 decisions 8 to 10, 14, 15 and
// 18), the tools of each connector the owner gave it (decisions 12
// and 16, ADR-0223), and the requests it sends with the owner's
// secrets (ADR-0227). It dispatches each call to the domains as the
// bot that made it, from the task it has in hand, and knows no
// transport: bottool/daemon carries the calls over interface 12.
package bottool

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// Entry is the name of the tools entry a bot declares for the hub's
// tools, the one tool server a bot of the desktop declares.
const Entry = "hub"

// Tool is one tool the hub serves, as a bot's model reads it.
type Tool struct {
	Name        string
	Description string
	// Schema is the JSON Schema of the call's arguments, an object.
	Schema json.RawMessage
	// Annotations are the tool's MCP annotations, nil where it says none.
	Annotations json.RawMessage
}

// Call is one call a bot made. Bot and Task are what the daemon knows
// of it, never what the bot names.
type Call struct {
	Bot string
	// Task is the identifier of the message the bot's task in hand
	// handles.
	Task      string
	Name      string
	Arguments json.RawMessage
	// GitHubReached says that the turn's shell or browser had reached
	// GitHub when the call arrived.
	GitHubReached bool
	// seen keeps what one call has already asked of a bot with no sandbox.
	seen *seen
}

// Answer is what a call is answered. A failed one tells the bot why,
// which its model reads.
type Answer struct {
	Text string
	// Structured is the answer as an object, where it is one.
	Structured json.RawMessage
	Failed     bool
	// Unknown is a failed answer of what was done, or may have been.
	// Nothing tells the bot to make such a call again.
	Unknown bool
}

// Service is the hub's tools.
type Service interface {
	// Lists answers the tools the hub serves each bot now: its own, and
	// the tools of each connector the bot is given.
	Lists(ctx context.Context) (Lists, error)
	// Given answers the connectors each bot is given now, which Lists
	// follows: where it changed, the lists are out of date.
	Given(ctx context.Context) (Given, error)
	// Ready asks garam which tools of its organization's connections bot
	// has in the run that ctx names, and answers bot's list with them,
	// false of a bot that no organization has registered. Where garam did
	// not say, the error is why and the list holds the ones it had.
	Ready(ctx context.Context, bot string) (Lists, bool, error)
	// Call answers c. What it cannot do is a failed answer, never an
	// error: the call ends, and not the task.
	Call(ctx context.Context, c Call) Answer
	// EndTransfers stops the fetches and pushes of the turn task, which
	// has ended or is being stopped, and answers once they came back.
	EndTransfers(task string)
	// Confirmed does a write of GitHub's that the owner pressed for, held
	// to GitHub's number repository.
	Confirmed(ctx context.Context, bot string, repository int64, tool string, arguments json.RawMessage) ask.Outcome
	// Close stops every fetch and push, and none begins after it.
	Close()
}

// Messages is what the tools do with messages, and the check of a
// connector's call. message.Service is it.
type Messages interface {
	AddWait(ctx context.Context, bot, task string, when message.When) (message.Wait, error)
	Waits(ctx context.Context, bot, task string) ([]message.Wait, error)
	CancelWait(ctx context.Context, bot, task, id string) error
	StopAsked(ctx context.Context, id string) (bool, error)
	Send(ctx context.Context, d message.Draft) (message.Message, error)
	Inbox(ctx context.Context, participant string) ([]message.Mail, error)
	Exchanged(ctx context.Context, participant string) ([]message.Mail, error)
	MarkRead(ctx context.Context, participant, id string) error
	UseTool(ctx context.Context, bot, tool string) error
	OwnersChat(ctx context.Context, bot, task string) (bool, error)
	InHandOf(ctx context.Context, bot string) (message.Message, bool, error)
	ReachInTask(ctx context.Context, bot, to string) (held bool, err error)
	RecordToolUse(ctx context.Context, bot, task, tool string) error
	NameWork(ctx context.Context, bot, task, name string, done, total *int) error
	MarkTurn(ctx context.Context, bot, task string, marks message.Marks) error
	TurnMarked(ctx context.Context, bot, task string) (message.Marks, error)
	MarkWriters(ctx context.Context, bot, task string, repository int64) error
	TurnBearing(ctx context.Context, bot, task string) (message.Bearing, error)
	MarkItems(ctx context.Context, items []string, marks message.Marks) error
	ItemsMarked(ctx context.Context, items []string) (message.Marks, error)
	// Origin, Happened and Seen are message.Service's: what a bot writes
	// in a task, which may wake whom it goes to.
	Origin(ctx context.Context, bot, task string) (message.Origin, error)
	Happened(ctx context.Context, from, to, page string, o message.Origin) error
	Seen(ctx context.Context, bot, page string, upTo int64) error
	Changes(ctx context.Context) (int64, error)
	Woken(ctx context.Context, bot, task string) (bool, error)
	GivenWork(ctx context.Context, bot, task string) (bool, error)
	// AskersOf answers whose words bot is given of the request ref.
	AskersOf(ctx context.Context, bot, ref string) ([]string, error)
	// PressedFor says whether the owner pressed this turn into being for ref.
	PressedFor(ctx context.Context, bot, task, ref string) (bool, error)
}

// Participants is who a bot can address. participant.Service is it.
type Participants interface {
	List(ctx context.Context) ([]participant.Participant, error)
}

// Documents is what the tools do with documents. document.Service is
// it.
type Documents interface {
	List(ctx context.Context) ([]document.Summary, error)
	Get(ctx context.Context, id string) (document.Document, error)
	Create(ctx context.Context, author string, d document.Draft) (document.Document, error)
	Change(ctx context.Context, editor, id string, d document.Draft) (document.Document, error)
	Access(ctx context.Context, participant, id string) (document.Level, error)
	Images(ctx context.Context, id string) ([]document.Image, error)
	Folders(ctx context.Context) ([]document.Folder, []document.Rule, error)
	Version(ctx context.Context, id string, number int) (document.Version, error)
	History(ctx context.Context, id string) ([]document.Version, error)
	Undo(ctx context.Context, editor, id string, number int) (document.Document, error)
	Suggest(ctx context.Context, author string, s document.NewSuggestion) (document.Suggestion, error)
	Suggestions(ctx context.Context, id string) ([]document.Suggestion, error)
	Suggestion(ctx context.Context, id string) (document.Suggestion, error)
	DecideSuggestion(ctx context.Context, decider, id string, accept bool) (document.Suggestion, error)
	WriteCopy(ctx context.Context, author string, c document.NewCopy) (document.Copy, error)
	Copies(ctx context.Context, id string) ([]document.Copy, error)
	ViewCopy(ctx context.Context, id string) (document.CopyView, error)
	DecideCopy(ctx context.Context, decider, id string, apply bool) (document.Copy, error)
}

type service struct {
	// transfers are the fetches and pushes on their way.
	transfers transfers
	// keepCall is WithCallTurns's, nil for none.
	keepCall   func(ctx context.Context, bot, turn, call string) error
	leftMemory func(bot string) bool
	// keptHere is WithKeptHere's; nil keeps nobody.
	keptHere func(ctx context.Context, bot string) (bool, error)
	// unisolated is WithUnisolated's; nil says no bot is.
	unisolated   func(ctx context.Context, bot string) (bool, error)
	messages     Messages
	participants Participants
	documents    Documents
	board        Board
	coworks      Coworks
	connectors   Connectors
	github       GitHubWaits
	secrets      Secrets
	// restricted says whether a bot is served the messaging tools alone.
	restricted Restricted
	// inRun is WithRuns's; nil names no run.
	inRun func(ctx context.Context, bot, task string) (context.Context, error)
	// inHand answers ctx naming the run a bot is in; nil names none.
	inHand func(ctx context.Context, bot string) (context.Context, error)
	// automations holds the task of an automation's firing to what it
	// allows; nil holds none.
	automations Automations
	// applications makes the owner's asks to send an application; nil
	// makes none.
	applications Applications
	// apps answers the app connections bound to a registered bot; nil
	// answers none.
	apps AppConnections
	// connections is the organizations' connections that garam calls; nil
	// has none.
	connections     OrganizationConnections
	connectionTools connectionTools
	// channels answers whom a registered bot's mail goes to; nil answers
	// nobody.
	channels Channels
	// contacts is whom the registered bots can write to; nil answers
	// none.
	contacts Contacts
	// skills is the skills the registered bots are given; nil gives
	// none.
	skills Skills
	// ownSkills is the skills the owner's bots are given; nil gives none.
	ownSkills Skills
	// finder finds the skills the owner's bots could be given; nil finds
	// none.
	finder  SkillFinder
	remotes Remotes
	// held keeps what a bot sends another in a task until the owner
	// approves it; nil has the hub refuse it.
	held *HeldTasks
	// cards keeps what bots ask their owner with; nil asks by the old
	// tools' ways alone.
	cards Cards
	// workers is WithWorkers's; nil serves no tool for workers.
	workers *WorkerParts
	// asking holds ask_owner from its look for the same question to the
	// one it asks.
	asking sync.Mutex
	// reads serves garam's GitHub tools, nil where they are not served.
	reads GitHubReads
	// writes serves the tools that write GitHub, nil where they are not
	// served.
	writes GitHubWrites
}

// Automations says what the task of an automation's firing may call.
type Automations interface {
	// Permits says whether the task, the identifier of the message it
	// handles, may call the tool named tool: true for a task no
	// automation's firing gave, and else what that automation allows.
	Permits(ctx context.Context, task, tool string) (bool, error)
	// Names says whether an automation's firing gave the task and that
	// automation names the tool, which allowing every tool does not.
	Names(ctx context.Context, task, tool string) (bool, error)
}

// Option sets what NewService is given besides its parts.
type Option func(*service)

// WithLeftMemory has a bot's recall say that some of its memory is not
// among what it lists, where left answers so.
func WithLeftMemory(left func(bot string) bool) Option {
	return func(s *service) { s.leftMemory = left }
}

// WithKeptHere has a bot that kept says so of given nothing that began on
// another of the owner's devices.
func WithKeptHere(kept func(ctx context.Context, bot string) (bool, error)) Option {
	return func(s *service) { s.keptHere = kept }
}

// WithUnisolated has a bot that unisolated says so of, one that runs with no
// sandbox, read no message or task that only a bot that may ask it could
// have it act on (ADR-0451 decision 12).
func WithUnisolated(unisolated func(ctx context.Context, bot string) (bool, error)) Option {
	return func(s *service) { s.unisolated = unisolated }
}

// WithRuns has each call name the run of the task it comes from to
// garam: in answers ctx naming it, and ctx itself of a task that is
// none.
func WithRuns(in func(ctx context.Context, bot, task string) (context.Context, error)) Option {
	return func(s *service) { s.inRun = in }
}

// WithRunInHand has the lists made as the app begins hold what each bot
// has in the run it is in: inHand answers ctx naming it, and ctx itself
// of a bot that is in none.
func WithRunInHand(inHand func(ctx context.Context, bot string) (context.Context, error)) Option {
	return func(s *service) { s.inHand = inHand }
}

// WithAutomations holds each task an automation's firing gives to the
// tools that automation allows, before any other check (ADR-0320).
func WithAutomations(a Automations) Option {
	return func(s *service) { s.automations = a }
}

// Restricted says whether a bot is served the messaging tools, the
// board's and the Cowork's alone, the ones that reach its own chat and
// mail and the organization's products, orders and Cowork. A bot
// registered with an organization is: it is made from a SOUL and holds
// nothing of the owner's, so the owner's documents, connectors and
// secrets are neither listed to it nor served it (ADR-0258), and the
// board's and the Cowork's tools reach the platform as the bot itself
// (ADR-0275, ADR-0295). A nil Restricted restricts every bot, and an
// answer it cannot read restricts the bot it was asked of.
type Restricted func(ctx context.Context, bot string) (bool, error)

// NewService returns the tools over messages, participants, documents,
// the platform's board, the Coworks, connectors and secrets.
func NewService(
	messages Messages, participants Participants, documents Documents, board Board, coworks Coworks,
	connectors Connectors, secrets Secrets, restricted Restricted, options ...Option,
) Service {
	s := &service{
		messages: messages, participants: participants, documents: documents, board: board, coworks: coworks,
		connectors: connectors, secrets: secrets, restricted: restricted,
	}
	for _, o := range options {
		o(s)
	}
	if s.held != nil && s.cards != nil {
		s.held.OnHeld(s.noticed)
	}
	return s
}
