// Package errand runs the tasks an organization's member gave to a bot
// of their own on this PC (ADR-0398 decisions 8 to 17): each task and
// bot in a Bot of its own that works with garam's tools and the bot's
// skills alone, and knows nothing the owner's bot remembers.
package errand

import (
	"context"
	"encoding/json"
	"time"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/lib/errorx"
)

// State is where an errand stands.
type State string

// The states of an errand.
const (
	StateWaiting State = "waiting"
	StateWorking State = "working"
	StateAsking  State = "asking"
	StateStopped State = "stopped"
	StateOver    State = "over"
)

// Why is why a run ended without a word of its bot's.
type Why string

// Why a run ended.
const (
	// WhyFailed is a run that ended with nothing finished, asked, put
	// off or given back.
	WhyFailed Why = "failed"
	// WhyCutOff is a run whose key no process holds, or whose owner
	// paused or deleted the bot.
	WhyCutOff Why = "cut_off"
)

// Errand is one task a person gave to a bot of theirs. Bot is the bot's
// GRN, and Run the number of its last run.
type Errand struct {
	ID   string
	Org  string
	Page string
	// OfTask is set where the errand is a task's and no page's: Page is
	// then the task's ID, and garam asks the task's actions of its run.
	OfTask bool
	Bot    string
	Run    int
	State  State
}

// Taken is a run this PC took. Conversation names what the bot is to
// know of the runs before: another number is another conversation, and
// Fresh one that begins with this run.
type Taken struct {
	Run          int
	Conversation int
	Fresh        bool
	Cowork       Cowork
}

// OwnBot is a personal bot of this PC as garam holds it.
type OwnBot struct {
	// Name is the bot's name on this PC, and GRN what garam knows it by.
	Name string
	GRN  string
	// Off says the bot is switched off at garam.
	Off bool
}

var (
	// ErrOver is garam's answer to a run that is at work no longer.
	ErrOver = errorx.New(errorx.KindFailedPrecondition, "the errand's run is over")
	// ErrAsked is a write garam did not do and asked the owner about in
	// the bot's place, which ends the run.
	ErrAsked = errorx.New(errorx.KindFailedPrecondition, "nothing was written: your owner is asked first")
	// ErrGone is an errand Bot or a message the PC does not hold.
	ErrGone = errorx.New(errorx.KindNotFound, "the PC holds no such errand's bot")
	// ErrUnknown is an errand garam does not hold for the person.
	ErrUnknown = errorx.New(errorx.KindNotFound, "garam holds no such errand")
	// ErrUnserved is a garam that has no errands.
	ErrUnserved = errorx.New(errorx.KindUnimplemented, "garam has no errands")
)

// Garam is garam as the signed-in person.
type Garam interface {
	// List answers the errands of the person's bots that wait for this
	// PC or are at work, the longest waiting first.
	List(ctx context.Context) ([]Errand, error)
	// ClosedAt answers since when the errand's task is over for its
	// owner, the zero time where it is not, and ErrUnknown where garam
	// holds no such errand.
	ClosedAt(ctx context.Context, id string) (time.Time, error)
	// Take begins the errand's next run at this PC. clean says that the
	// PC knows of no outside words (ADR-0481) in what the run begins
	// with; where it is false garam is told nothing and marks the run.
	Take(ctx context.Context, e Errand, clean bool) (Taken, error)
	// End says that the run ended with no word of its bot's. A run that
	// is not the errand's last, or not at work, is left as it is.
	End(ctx context.Context, id string, run int, why Why) error
	// Restart has the errand, stopped at its run run, wait for this PC
	// again. ErrOver and ErrUnknown say that it is not to be.
	Restart(ctx context.Context, id string, run int) error
	// Question answers the id of what the errand's owner is asked now,
	// empty where it asks nothing.
	Question(ctx context.Context, e Errand) (string, error)
	// Bots answers the person's personal bots of this PC.
	Bots(ctx context.Context) ([]OwnBot, error)
}

// Cowork is garam as the bot within one run: every call presents the
// run's own token, which opens what the errand may and nothing else.
type Cowork interface {
	// Keep says that the run goes on.
	Keep(ctx context.Context) error
	// Ask asks the owner, who answers at garam. It ends the run.
	Ask(ctx context.Context, q Question) error
	// HandBack gives the task back to the owner with what is left. It
	// ends the run.
	HandBack(ctx context.Context, h HandBack) error
	// Task reads the errand's task, with what its bot last asked the
	// owner on it, nil where it asked nothing.
	Task(ctx context.Context) (tasktool.Detail, *Asked, error)
	Move(ctx context.Context, d tasktool.MoveDraft) (tasktool.Task, error)
	Page(ctx context.Context, id string) (Page, error)
	Create(ctx context.Context, d PageDraft) (id string, err error)
	Edit(ctx context.Context, id string, e PageEdit) (Edited, error)
	Comments(ctx context.Context, page string, q hubtool.CommentQuery) (hubtool.CommentList, error)
}

// Kind is what a bot asks its owner on an errand.
type Kind string

// The kinds of a question. KindReaders is garam's own, and
// KindHandedBack is what HandBack says.
const (
	KindQuestion   Kind = "question"
	KindRead       Kind = "read"
	KindCopy       Kind = "copy"
	KindReaders    Kind = "readers"
	KindHandedBack Kind = "handed_back"
)

// Question is what a bot asks its owner. Page goes with KindRead, and
// Length and Skill with KindCopy: the copied words stay on this PC.
type Question struct {
	Kind    Kind
	Text    string
	// Context is set with KindQuestion alone.
	Context string
	Buttons []tasktool.Button
	Page    string
	Length  int
	Skill   string
}

// HandBack is a task given back to the owner.
type HandBack struct {
	Done string `json:"done"`
	Left string `json:"left"`
	Why  string `json:"why"`
}

// Asked is a question as garam keeps it.
type Asked struct {
	Kind Kind
	// Question is it as a task's question, with its answer.
	Question tasktool.Question
	Length   int
	Skill    string
	// Let says the owner pressed that it may be done.
	Let bool
}

// Page is a page as its lines.
type Page struct {
	ID       string
	Title    string
	Version  int
	Lines    []hubtool.Block
	Children []Child
	// More says there are children that were not read.
	More bool
}

// Child is a page under another.
type Child struct{ ID, Title string }

// PageDraft is a page to be made.
type PageDraft struct{ Parent, Title, Body string }

// PageEdit is a change to a page's lines as they were at Version.
type PageEdit struct {
	Version int
	Changes []LineChange
}

// LineChange changes the line Line, takes it out where Text is nil, or
// puts a new one after After, first where After is empty too.
type LineChange struct {
	Line  string  `json:"line,omitempty"`
	After string  `json:"after,omitempty"`
	Was   *string `json:"was,omitempty"`
	Text  *string `json:"text,omitempty"`
}

// Edited is how an edit went. Where Again is set nothing was written:
// Lines moved or another bot is at them.
type Edited struct {
	Version int
	Again   bool
	Writing bool
	Lines   []string
}

// Skill is one of a bot's skills: its text files by their paths in it.
type Skill struct {
	Name  string
	Files map[string]string
}

// Persona is what an owner wrote of a bot, which its errands may not
// copy into what others read.
type Persona struct {
	Soul         string
	Instructions string
	// Guide is the text its engine reads beside them.
	Guide  string
	Skills []Skill
}

// Reason is why a bot of this PC can do no errand, or why its last run
// ended.
type Reason string

// passes says whether what ended a run for r goes by without its owner
// starting the errand again, which then goes on by itself.
func (r Reason) passes() bool { return r == ReasonPaused || r == ReasonKeyLimit }

// The reasons of this PC. Those of the bot's engine and its accounts are
// the daemon's own, passed on as it names them.
const (
	// ReasonDeveloperMode is a PC whose daemon runs bots unsandboxed.
	ReasonDeveloperMode Reason = "developerMode"
	// ReasonDaemonOlder is a daemon that says nothing of errands.
	ReasonDaemonOlder Reason = "daemonOlder"
	// ReasonPaused is a bot its owner paused.
	ReasonPaused Reason = "paused"
	// ReasonWorkspace is a bot that works in a place of its owner's own
	// making, which nothing is known to keep an errand in.
	ReasonWorkspace Reason = "workspace"
	// ReasonKeyGiven is a bot that runs on a key its owner gave the
	// engine itself.
	ReasonKeyGiven Reason = "keyGiven"
	// ReasonKeyLimit is a bot that used up its model key's tokens for
	// the day.
	ReasonKeyLimit Reason = "keyLimit"
	// ReasonUnanswered is the daemon's of an engine it does not know
	// yet, and ReasonChecking is that while it has just begun to ask.
	ReasonUnanswered Reason = "engineUnanswered"
	ReasonChecking   Reason = "checking"
)

// Progress is how the message a run gave its Bot stands.
type Progress struct {
	Started bool
	Ended   bool
	// Waits is why the Bot cannot go on, for want of an account or the
	// like, and empty where it can.
	Waits Reason
}

// Place is the PC's own place as errands use it.
type Place interface {
	// Unable answers why the bot can do no errand now, empty where it
	// can. A reason it does not know is one.
	Unable(ctx context.Context, bot string) (Reason, error)
	// Paused says whether the owner's bot is stopped, or answers ErrGone.
	Paused(ctx context.Context, bot string) (bool, error)
	// Persona reads what the owner wrote of the bot.
	Persona(ctx context.Context, bot string) (Persona, error)
	// Declare writes the errand Bot name after the owner's bot as it is
	// now, with persona's instructions, serving tools.
	Declare(ctx context.Context, name, bot string, persona Persona, tools []tasktool.Tool) error
	// Give starts the errand Bot name on the message id, which it may
	// have been given before and not have ended.
	Give(ctx context.Context, name, id, text string) error
	Read(ctx context.Context, name, id string) (Progress, error)
	// Settle stops the errand Bot name at once and takes the message id,
	// which may be empty. held says the message is the Bot's still: one
	// cut short waits for the Bot to go on. What the Bot knows of the
	// conversation stays.
	Settle(ctx context.Context, name, id string) (held bool, err error)
	// Remove deletes the errand Bot name with all it holds. One that is
	// gone is no error.
	Remove(ctx context.Context, name string) error
	// Idle answers the errand Bots the place holds that are stopped and
	// were last declared before before.
	Idle(ctx context.Context, before time.Time) ([]string, error)
	// RemoveIdle is Remove of one Idle answered, which it looks at again:
	// one no longer idle is left.
	RemoveIdle(ctx context.Context, name string, before time.Time) error
}

// Keys gives an errand's Bot what its owner's bot uses to reach its
// model.
type Keys interface {
	// Follow gives every errand Bot kept now its owner's bot's model
	// key, and has the place know of them.
	Follow(ctx context.Context) error
	// Spent says whether the bot used up a model key's tokens for the
	// day, its errands' among them.
	Spent(ctx context.Context, bot string) (bool, error)
	// DayLimits names the bot's model keys with the tokens its owner lets
	// it use of each in a day, empty where they set no such limit.
	DayLimits(ctx context.Context, bot string) (string, error)
}

// Workspace is the Bot one task and bot works in, kept while its
// conversation is.
type Workspace struct {
	// Name is the errand Bot's name.
	Name string
	Org  string
	Page string
	// Bot is the owner's bot's GRN, and BotName its name on this PC.
	Bot          string
	BotName      string
	Conversation int
	// Errand and Run are the last run, and Message what it gave the Bot,
	// empty once it was taken.
	Errand  string
	Run     int
	Message string
	LastRun time.Time
	// Why is why the last run ended without a word of its bot's, empty
	// where it did not or nothing is known of it.
	Why Reason
	// Stopped is when that was, and stays once Why is forgotten.
	Stopped time.Time
	// DayLimits are the Keys.DayLimits of the bot then, where a day's
	// limit ended the run.
	DayLimits string
	// Clean says that the Bot holds nothing the PC does not know to be
	// free of outside words. One kept by a release that did not write it
	// is not known to be.
	Clean bool
}

// goesOn says whether w's errand may still go on by itself.
func (w Workspace) goesOn() bool { return w.Why.passes() && time.Since(w.Stopped) < goesOnFor }

// spent says whether the day that limits ended w's run in lasts and they
// are the same. What was used is counted while the app runs alone, so an
// app started again knows of it by this.
func (w Workspace) spent(limits string) bool {
	const day = 24 * time.Hour
	return w.DayLimits != "" && w.DayLimits == limits && !w.Stopped.Before(time.Now().UTC().Truncate(day))
}

// Passage is a part of the owner's own words that a bot was to write
// where others read. Text is as the bot wrote it.
type Passage struct {
	ID int64 `json:"-"`
	// Question is garam's id of the question whether it may be written,
	// empty where that was not read: no answer is about it then.
	Question string `json:"-"`
	Skill    string `json:"skill"`
	Text     string `json:"text"`
	// Let says the owner let it be written.
	Let bool `json:"-"`
}

// Repository keeps the workspaces and what their bots were not let
// write.
type Repository interface {
	Workspaces(ctx context.Context) ([]Workspace, error)
	// Workspace answers the one whose Bot is name, and false for none.
	Workspace(ctx context.Context, name string) (Workspace, bool, error)
	// Keep keeps w in place of the one of its name.
	Keep(ctx context.Context, w Workspace) error
	// Forget forgets the workspace name with its passages.
	Forget(ctx context.Context, name string) error
	// Passages answers the workspace's, the latest last.
	Passages(ctx context.Context, name string) ([]Passage, error)
	AddPassage(ctx context.Context, name string, p Passage) (id int64, err error)
	// AskPassage keeps that the question is about the passage id.
	AskPassage(ctx context.Context, id int64, question string) error
	// LetPassage marks the passage id as one the owner let be written.
	LetPassage(ctx context.Context, id int64) error
}

// decode reads a call's arguments.
func decode(arguments json.RawMessage, into any) error { return tasktool.Decode(arguments, into) }
