package account

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/tasktool"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// notOfOrganization stands for what somebody is called who is not known
// to be in the organization now.
const notOfOrganization = "[Name left out: not known to be in this organization]"

// taskWords makes what garam answered of an organization's tasks what a
// bot reads. All words of a task pass one of its methods, which keep
// whether outside words may be among them (ADR-0481 decision 17):
// garam's mark where it keeps one, and true where it keeps none or says
// nothing.
//
// garam keeps none of what somebody is called, and whoever left the
// organization may call themselves anything since. So a person is
// called what the list of its members says, and nobody else by a name.
type taskWords struct {
	// organization is whose tasks they are, and members what its members
	// are called, by GRN. Where members is nil every name stands as garam
	// answers it, and no bot of the organization is given that.
	organization string
	// self is the bot they are given to, by GRN.
	self    string
	members func() map[string]string
	// outside says outside words may be in what was made so far, and
	// titled that a preview named in it what a link leads to.
	outside, titled bool
}

// bears keeps garam's mark of something, nil where it says none.
func (w *taskWords) bears(mark *platformsdk.OutsideWords) {
	w.outside = w.outside || mark == nil || bool(*mark)
}

func (w *taskWords) person(p platformsdk.TaskPerson) tasktool.Person {
	out := tasktool.Person{ID: p.Id, Name: p.Name, Bot: p.Bot, Standing: tasktool.StandingInOrg}
	if w.members == nil || w.ofOrganization(p.Id) {
		return out
	}
	name, ok := w.members()[p.Id]
	if !ok {
		name, out.Standing = notOfOrganization, tasktool.StandingUnknown
	}
	out.Name = name
	return out
}

// ofOrganization says whether id is a bot or a seat of the
// organization, which nobody outside it names.
func (w *taskWords) ofOrganization(id string) bool {
	within, ok := strings.CutPrefix(id, "grn:"+w.organization+"/iam/")
	return ok && (strings.HasPrefix(within, "bot/") || strings.HasPrefix(within, "seat/"))
}

func (w *taskWords) optional(p *platformsdk.TaskPerson) *tasktool.Person {
	if p == nil {
		return nil
	}
	out := w.person(*p)
	return &out
}

// move is a move, whose note bears the mark of its task alone.
func (w *taskWords) move(m platformsdk.TaskMove) tasktool.Move {
	out := tasktool.Move{
		ID: m.Id, Move: string(m.Move), At: m.At, Status: string(m.Status),
		To: w.optional(m.To), Note: text(m.Note), Question: text(m.Question),
	}
	// garam's own moves name nobody.
	if m.By != nil {
		out.By = w.person(*m.By)
	}
	return out
}

// moves are the latest moves of t, the first first, out of garam's
// answer, which has the latest first. One made since t was read may
// hold what t's mark does not say.
func (w *taskWords) moves(t platformsdk.Task, latest []platformsdk.TaskMove) []tasktool.Move {
	w.outside = w.outside || len(latest) > 0 && latest[0].Id != t.Last.Id
	var out []tasktool.Move
	for i := len(latest) - 1; i >= 0; i-- {
		out = append(out, w.move(latest[i]))
	}
	return out
}

func (w *taskWords) task(t platformsdk.Task) tasktool.Task {
	w.bears(t.Outside)
	out := tasktool.Task{
		ID: t.Id, Title: t.Title, Status: string(t.Status), Stage: string(t.Stage),
		Assignee: w.person(t.Assignee), RequestedBy: w.person(t.RequestedBy),
		Accountable: w.optional(t.Accountable), Next: w.optional(t.Next), Due: text(t.Due),
		Last: w.move(t.Last), OpenQuestions: t.Questions, Comments: t.Comments,
	}
	for _, m := range t.Moves {
		out.Moves = append(out.Moves, string(m))
	}
	if t.Helpers != nil {
		for _, h := range *t.Helpers {
			out.Helpers = append(out.Helpers, w.person(h))
			out.Helping = out.Helping || w.self != "" && h.Id == w.self
		}
	}
	if t.Unshared != nil {
		for _, u := range *t.Unshared {
			out.Unshared = append(out.Unshared, u.Link)
		}
	}
	return out
}

func (w *taskWords) question(q platformsdk.TaskQuestion) tasktool.Question {
	w.bears(q.Outside)
	out := tasktool.Question{
		ID: q.Id, Text: q.Text, By: w.person(q.By), At: q.At, Yours: q.Yours, Withdrawn: q.WithdrawnAt != nil,
	}
	for _, b := range q.Buttons {
		out.Buttons = append(out.Buttons, tasktool.Button{Label: b.Label, Kind: string(b.Kind), Note: text(b.Note)})
	}
	if a := q.Answer; a != nil {
		w.bears(a.Outside)
		out.Answer = &tasktool.Answer{Button: a.Button, Label: text(a.Label), Words: text(a.Words), By: w.person(a.By), At: a.At}
	}
	return out
}

func (w *taskWords) comment(c platformsdk.TaskComment) tasktool.Comment {
	w.bears(c.Outside)
	return tasktool.Comment{ID: c.Id, By: w.person(c.By), Body: c.Body, At: c.At, Edited: c.EditedAt != nil}
}

// links are links as their previews tell of them. garam keeps the mark
// of what one leads to and does not answer it, so what a preview says
// of it is kept apart. Of a marked one garam says nothing in a run of
// given work.
func (w *taskWords) links(previews []platformsdk.LinkPreview) []tasktool.Link {
	var out []tasktool.Link
	for _, p := range previews {
		l := tasktool.Link{ID: p.Link, State: string(p.State), Kind: text(p.Kind), Title: text(p.Title)}
		w.titled = w.titled || l.Kind != "" || l.Title != ""
		out = append(out, l)
	}
	return out
}

// How long a list of an organization's members is gone by, and how long
// one that could not be read is not asked for again. Whoever leaves is
// called what they were called as a member for so long.
const (
	membersFor     = time.Minute
	membersAgain   = 10 * time.Second
	membersReadFor = 5 * time.Second
)

// memberLists are the lists of members that were read last, by who read
// them and the organization.
type memberLists struct {
	mu   sync.Mutex
	read map[string]*memberList
}

// memberList is what the members are called, by GRN, nil of a list that
// could not be read. What fills held has it: one is read by one call at
// a time, and holds up no other organization's.
type memberList struct {
	held  chan struct{}
	names map[string]string
	until time.Time
}

// hold is the list of key, which the caller has until it releases it,
// and false where ctx ended first.
func (l *memberLists) hold(ctx context.Context, key string) (list *memberList, release func(), ok bool) {
	l.mu.Lock()
	if l.read == nil {
		l.read = map[string]*memberList{}
	}
	if list = l.read[key]; list == nil {
		list = &memberList{held: make(chan struct{}, 1)}
		l.read[key] = list
	}
	l.mu.Unlock()
	select {
	case list.held <- struct{}{}:
		return list, func() { <-list.held }, true
	case <-ctx.Done():
		return nil, nil, false
	}
}

// memberNames is what the members of org are called who are not
// suspended, by GRN, as the signed-in person lists them. It is empty
// where the list cannot be read: none older than membersFor is used.
func (c *Client) memberNames(ctx context.Context, org string) map[string]string {
	person, err := c.session.Person()
	if err != nil {
		return nil
	}
	now := c.now
	if now == nil {
		now = time.Now
	}
	list, release, ok := c.members.hold(ctx, person+" "+org)
	if !ok {
		return nil
	}
	defer release()
	began := now()
	if began.Before(list.until) {
		return list.names
	}
	names := c.readMemberNames(ctx, org)
	if names == nil && ctx.Err() != nil {
		// Whoever asked went away, which says nothing of garam.
		return nil
	}
	if list.names, list.until = names, began.Add(membersFor); names == nil {
		list.until = now().Add(membersAgain)
	}
	return names
}

// readMemberNames is nil where garam answers no list.
func (c *Client) readMemberNames(ctx context.Context, org string) map[string]string {
	ctx, cancel := context.WithTimeout(ctx, membersReadFor)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil
	}
	resp, err := api.ListOrgMembersWithResponse(ctx, org)
	if err != nil || resp.JSON200 == nil {
		return nil
	}
	names := make(map[string]string, len(*resp.JSON200))
	for _, m := range *resp.JSON200 {
		if m.SuspendedAt == nil {
			names[m.UserGrn] = text(m.Nickname)
		}
	}
	return names
}
