package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/presence"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// registrations reads this PC's registrations. registeredbot.Service
// is it.
type registrations interface {
	List(ctx context.Context) ([]registeredbot.Registration, error)
}

// personalList reads the person's personal bots at garam.
// account.RegisteredBots is it.
type personalList interface {
	PersonalBots(ctx context.Context) ([]account.PersonalBot, error)
}

// runnerReports tells garam of this PC's bots. account.RegisteredBots
// is it.
type runnerReports interface {
	ReportRunner(ctx context.Context, r account.RunnerReport) (account.RunnerAnswer, error)
}

type presenceRunner struct {
	garam runnerReports
	waits func()
	// requested is called where a request from outside waits.
	requested func()
}

// NewPresenceRunner hands presence's reports to garam and reads its
// answers back. waits is called at each answer that says an errand waits
// for a bot of this PC, and requested at each that says a request from
// outside does.
func NewPresenceRunner(garam runnerReports, waits, requested func()) presence.Runner {
	return presenceRunner{garam: garam, waits: waits, requested: requested}
}

// ReportRunner implements presence.Runner.
func (p presenceRunner) ReportRunner(ctx context.Context, r presence.Report) (presence.Answer, error) {
	report := account.RunnerReport{Revision: r.Revision, All: r.All}
	for _, c := range r.Changes {
		report.Changes = append(report.Changes, account.RunnerBot{GRN: c.GRN, State: string(c.State)})
	}
	answer, err := p.garam.ReportRunner(ctx, report)
	if errors.Is(err, account.ErrRunnerUnserved) {
		return presence.Answer{}, presence.ErrUnserved
	}
	if err != nil {
		return presence.Answer{}, err
	}
	if answer.Errands {
		p.waits()
	}
	if answer.Webhooks {
		p.requested()
	}
	return presence.Answer{Revision: answer.Revision, Refused: answer.Refused}, nil
}

type presenceRoster struct {
	registered registrations
	garam      personalList
	removed    *PersonalRemovals
	// personal is garam's last answer, kept through a failed read.
	personal []account.PersonalBot
}

// NewPresenceRoster lists the bots garam is told about: the registered
// ones, each as its organization's, and the personal ones.
func NewPresenceRoster(registered registrations, garam personalList, removed *PersonalRemovals) presence.Roster {
	return &presenceRoster{registered: registered, garam: garam, removed: removed}
}

func (r *presenceRoster) Members(ctx context.Context) ([]presence.Member, error) {
	all, err := r.registered.List(ctx)
	if err != nil {
		return nil, err
	}
	personal, personalErr := r.garam.PersonalBots(ctx)
	if personalErr == nil {
		r.personal = personal
	}
	members := []presence.Member{}
	for _, reg := range all {
		if reg.State == registeredbot.StateActive && reg.Bot != "" && reg.Paused == "" {
			members = append(members, presence.Member{
				Name: reg.Bot, GRN: account.RegisteredBotGRN(reg.Organization, reg.Slug), Registered: true,
			})
		}
	}
	for _, b := range r.personal {
		// An ended registration's bot is none of the personal ones.
		if r.removed.holds(b.Name) || slices.ContainsFunc(all, func(reg registeredbot.Registration) bool { return reg.Bot == b.Name }) {
			continue
		}
		members = append(members, presence.Member{Name: b.Name, GRN: b.GRN, Off: b.Off})
	}
	return members, personalErr
}

// heldMoves reads what bots sent in tasks and comments that waits for
// the owner. bottool.HeldTasks is it.
type heldMoves interface {
	List(ctx context.Context) ([]bottool.HeldTask, error)
	Comments(ctx context.Context) ([]bottool.HeldComment, error)
}

type presenceWork struct {
	messages message.Service
	// held is nil where the hub holds none.
	held heldMoves
}

// NewPresenceWork reads a bot's task in hand off the hub. held is nil
// where the hub holds nothing a bot sends in a task.
func NewPresenceWork(messages message.Service, held *bottool.HeldTasks) presence.Work {
	if held == nil {
		return presenceWork{messages: messages}
	}
	return presenceWork{messages: messages, held: held}
}

// InHand implements presence.Work. A task is the owner's, which no
// organization is told of, unless its message is recorded as an
// organization's work: one the hub keeps none of is too. It waits
// where the hub holds something of the bot's, asked since the task was
// sent, for the owner to decide.
func (w presenceWork) InHand(ctx context.Context, bot string) (presence.Task, error) {
	all, err := w.messages.InHandMessages(ctx, bot)
	if err != nil || len(all) == 0 {
		return presence.Task{Owners: true}, err
	}
	// One task of an organization's makes what the bot does its work.
	owners, since := true, all[0].SentAt
	for _, m := range all {
		owners = owners && !m.ForOrganization
		if m.SentAt.Before(since) {
			since = m.SentAt
		}
	}
	waiting, err := w.waiting(ctx, bot, since.Truncate(time.Millisecond))
	return presence.Task{Owners: owners, Waiting: waiting}, err
}

// waiting says whether something of bot's from since on waits for the
// owner.
func (w presenceWork) waiting(ctx context.Context, bot string, since time.Time) (bool, error) {
	mine := func(who string, at time.Time) bool { return who == bot && !at.Before(since) }

	messages, errMessages := w.messages.Held(ctx)
	requests, errRequests := w.messages.Requests(ctx)
	asks, errAsks := w.messages.Asks(ctx)
	found := slices.ContainsFunc(messages, func(m message.Message) bool { return mine(m.Sender, m.SentAt) }) ||
		slices.ContainsFunc(requests, func(r message.Request) bool {
			return r.State == message.RequestOpen && mine(r.Principal, r.AskedAt)
		}) ||
		slices.ContainsFunc(asks, func(a message.Ask) bool { return a.State == message.AskOpen && mine(a.Bot, a.AskedAt) })
	err := errors.Join(errMessages, errRequests, errAsks)
	if w.held == nil {
		return found, err
	}
	tasks, errTasks := w.held.List(ctx)
	comments, errComments := w.held.Comments(ctx)
	found = found ||
		slices.ContainsFunc(tasks, func(t bottool.HeldTask) bool {
			return t.State == bottool.TaskHeld && mine(t.Bot, t.HeldAt)
		}) ||
		slices.ContainsFunc(comments, func(c bottool.HeldComment) bool {
			return c.State == bottool.TaskHeld && mine(c.Bot, c.HeldAt)
		})
	return found, errors.Join(err, errTasks, errComments)
}
