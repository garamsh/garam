package bottool

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

// Comments is what is said about the pages of a Cowork as each bot
// reads and writes it (ADR-0379). A page is named by its ID, and in the
// owner's Cowork on.Unshared says, of a conversation, whether this PC
// alone holds it.
type Comments interface {
	// Title answers the page's, where the bot may read what is said
	// about it.
	Title(ctx context.Context, bot, page string) (string, error)
	List(ctx context.Context, bot string, on document.CommentedPage, q document.CommentQuery) (document.CommentList, error)
	// Blocks answers the lines of the page's body as a place names them.
	Blocks(ctx context.Context, bot, page string) ([]document.CommentBlock, error)
	// Add comments as bot. It answers ErrUnsure where it cannot tell
	// whether it did.
	Add(ctx context.Context, bot string, on document.CommentedPage, d document.CommentDraft) (document.Comment, error)
	// Resolve resolves the conversation id, or reopens it.
	Resolve(ctx context.Context, bot string, on document.CommentedPage, id string, resolved bool) error
	// Notices answers the rows of bot's Inbox that are no mail, the
	// latest first, and whether there are more. They are answered
	// whether or not the bot's Cowork is on.
	Notices(ctx context.Context, bot string, unread bool) (notices []Notice, more bool, err error)
	ReadNotices(ctx context.Context, bot string, ids []string) error
}

// Notice is a row of a bot's Inbox that is no mail: one thing that
// happened in a task, on a page or to the bot (ADR-0475 decision 9).
type Notice struct {
	ID string
	// Kind is the row's, and What the move, comment or event it is of.
	Kind, What string
	// Link names what it is of, and Task, Page, Comment and Thread the
	// same where the tools take them.
	Link, Task, Page, Comment, Thread string
	// Share names a page someone shared with the bot.
	Share       string
	Title, Line string
	// LineBy is who wrote Line on this PC, who may not be By.
	LineBy string
	// Turn says the row waits for the bot.
	Turn bool
	By   document.CommentPerson
	// Standing is By's as garam says it, empty on a row of this PC's.
	Standing tasktool.Standing
	At       time.Time
	Read     bool
	// Outside says outside words may be in a row of an organization's.
	Outside bool
}

// OwnersComments is the comments of the owner's own Cowork, which keeps
// the ID a comment is made under.
type OwnersComments interface {
	Comments
	// Commented says whether the comment key was made on the page.
	Commented(ctx context.Context, page, key string) (bool, error)
	// Here refuses whom is no participant of this PC.
	Here(ctx context.Context, who string) error
}

// comments answers the comments of a bot, registered with an
// organization or not, nil where the hub reaches none.
func (c Coworks) comments(registered bool) Comments {
	if registered {
		return c.OrganizationComments
	}
	if c.PersonalComments == nil {
		return nil
	}
	return c.PersonalComments
}

// ErrOnCopy is hubtool.ErrOnCopy, with a kind.
var ErrOnCopy = errorx.New(errorx.KindFailedPrecondition, hubtool.ErrOnCopy.Error())

// commentsAs is the comments of a Cowork as the bot of one call.
type commentsAs struct {
	service  *service
	comments Comments
	call     Call
	// limited says the bot is registered with an organization, whose
	// Cowork it is.
	limited bool
}

var _ hubtool.Comments = commentsAs{}

// Personal implements hubtool.Comments.
func (a commentsAs) Personal() bool { return !a.limited }

// Self implements hubtool.Comments.
func (a commentsAs) Self(ctx context.Context) (string, error) {
	w, err := a.service.coworkOf(a.limited)
	if err != nil {
		return "", err
	}
	return w.Self(ctx, a.call.Bot)
}

// Title implements hubtool.Comments.
func (a commentsAs) Title(ctx context.Context, page string) (string, error) {
	title, err := a.comments.Title(ctx, a.call.Bot, page)
	if err != nil {
		return "", err
	}
	return title, a.service.took(ctx, a.call, a.limited, page)
}

func (a commentsAs) on(p hubtool.CommentedPage) document.CommentedPage {
	return document.CommentedPage{Page: p.Page, Unshared: p.Unshared}
}

// person is a writer where they stand to the bot. What is said on a
// shared copy is said under the names of the platform, which this PC
// does not vouch for.
func (a commentsAs) person(p document.CommentPerson, unshared bool) tasktool.Person {
	out := tasktool.Person{ID: p.ID, Name: p.Name, Bot: p.Bot, Standing: tasktool.StandingUnknown}
	switch {
	case a.limited:
		out.Standing = tasktool.StandingInOrg
	case unshared && p.ID == participant.OwnerID:
		out.Standing = tasktool.StandingOwner
	case unshared && p.Bot && !strings.HasPrefix(p.ID, "grn:"):
		out.Standing = tasktool.StandingOwnersBot
	}
	return out
}

func (a commentsAs) comment(c document.Comment, unshared bool) hubtool.Comment {
	out := hubtool.Comment{
		ID: c.ID, Thread: c.Thread, By: a.person(document.CommentPerson{ID: c.Author, Name: c.Name, Bot: c.Bot}, unshared),
		Body: c.Body, At: c.At, Edited: c.EditedAt != nil, Deleted: c.Deleted, Unreached: c.Unreached, Unshared: c.Unshared,
	}
	if c.Resolved != nil {
		by := a.person(c.Resolved.By, unshared)
		out.ResolvedBy = &by
	}
	return out
}

// List implements hubtool.Comments.
func (a commentsAs) List(ctx context.Context, on hubtool.CommentedPage, q hubtool.CommentQuery) (hubtool.CommentList, error) {
	if err := a.mayRead(ctx, on.Page); err != nil {
		return hubtool.CommentList{}, err
	}
	l, err := a.comments.List(ctx, a.call.Bot, a.on(on), document.CommentQuery(q))
	if err != nil {
		return hubtool.CommentList{}, err
	}
	out := hubtool.CommentList{Next: l.Next}
	switch {
	case l.CopyUnread != nil:
		out.Unread = "the conversations on the page's shared copy could not be read now"
	case l.OwnUnread != nil:
		out.Unread = "the conversations this PC keeps could not be read"
	}
	for _, t := range l.Threads {
		one := hubtool.Thread{
			ID: t.ID, First: a.comment(t.First, t.Unshared), Count: t.Count, LastAt: t.LastAt, Unshared: t.Unshared,
		}
		if t.Place != nil {
			one.Place = &hubtool.Words{Quote: t.Place.Quote, Lost: t.Place.Start == nil}
		}
		out.Threads = append(out.Threads, one)
	}
	here := on.Unshared != nil && *on.Unshared
	for _, c := range l.Comments {
		out.Comments = append(out.Comments, a.comment(c, here))
	}
	// What is said on a shared copy is said under the platform's names.
	shared := len(l.Comments) > 0 && !here
	for _, t := range l.Threads {
		shared = shared || !t.Unshared
	}
	return out, a.service.took(ctx, a.call, a.limited || shared)
}

// mayRead is errWaiting where page is a task that the bot is not given:
// what is said on it quotes its title and its lines.
func (a commentsAs) mayRead(ctx context.Context, page string) error {
	if a.limited {
		return nil
	}
	return a.service.notAnothers(ctx, a.call, page)
}

// Blocks implements hubtool.Comments.
func (a commentsAs) Blocks(ctx context.Context, page string) ([]hubtool.Block, error) {
	blocks, err := a.comments.Blocks(ctx, a.call.Bot, page)
	out := make([]hubtool.Block, 0, len(blocks))
	for _, b := range blocks {
		out = append(out, hubtool.Block(b))
	}
	if err != nil {
		return nil, err
	}
	return out, a.service.took(ctx, a.call, a.limited, page)
}

// Add implements hubtool.Comments: it makes the comment, or holds it for
// the owner and answers errHeld.
func (a commentsAs) Add(ctx context.Context, p hubtool.CommentedPage, d hubtool.CommentDraft) (hubtool.Comment, error) {
	on, draft := a.on(p), document.CommentDraft{Body: d.Body, Thread: d.Thread}
	if d.Place != nil {
		draft.Place = &document.CommentPlaceDraft{
			Quote: d.Place.Quote, Before: d.Place.Before, After: d.Place.After, Block: d.Place.Block,
		}
	}
	r, err := a.reached(ctx, d)
	if err != nil {
		return hubtool.Comment{}, err
	}
	// A comment marks its page, one that waits for the owner too.
	if err := a.service.left(ctx, a.call, on.Page); err != nil {
		return hubtool.Comment{}, err
	}
	var c document.Comment
	if r.held {
		err = a.hold(ctx, on, draft, r)
	} else {
		c, err = a.comments.Add(ctx, a.call.Bot, on, draft)
	}
	if errors.Is(err, cowork.ErrPlaceRepeated) {
		err = hubtool.ErrRepeated
	}
	return a.comment(c, c.Unshared), err
}

// Resolve implements hubtool.Comments.
func (a commentsAs) Resolve(ctx context.Context, on hubtool.CommentedPage, id string, resolved bool) error {
	return a.comments.Resolve(ctx, a.call.Bot, a.on(on), id, resolved)
}

var _ hubtool.Notices = commentsAs{}

// Notices implements hubtool.Notices. A row's words are held from the
// bot as those of a list of its tasks are.
func (a commentsAs) Notices(ctx context.Context, unread bool) ([]hubtool.Notice, bool, error) {
	all, more, err := a.comments.Notices(ctx, a.call.Bot, unread)
	if err != nil {
		return nil, false, err
	}
	out := make([]hubtool.Notice, 0, len(all))
	for _, n := range all {
		one := hubtool.Notice{
			ID: n.ID, Kind: n.Kind, What: n.What, Link: n.Link, Task: n.Task, Page: n.Page,
			Comment: n.Comment, Thread: n.Thread, Share: n.Share, Title: n.Title, Line: n.Line, Turn: n.Turn,
			By: a.person(n.By, !a.limited), At: n.At, Read: n.Read,
		}
		if n.Standing != "" {
			one.By.Standing = n.Standing
		}
		if !a.limited {
			if err := a.held(ctx, &one, n.LineBy); err != nil {
				return nil, false, err
			}
		}
		if !a.limited && n.Page != "" && n.Comment != "" {
			// This PC tells its bots of the comments it holds alone.
			here := true
			one.Unshared = &here
		}
		out = append(out, one)
	}
	if !a.limited || len(all) == 0 {
		return out, more, nil
	}
	if err := a.service.isolated(ctx, a.call); err != nil {
		return nil, false, err
	}
	outside, items := false, make([]string, 0, len(all))
	for _, n := range all {
		outside, items = outside || n.Outside, append(items, cmp.Or(n.Task, n.Page))
	}
	return out, more, a.service.tookOrganizations(ctx, a.call, outside, items...)
}

// held takes from a row of the owner's own space the words its bot is
// not given: those of a marked item and, of a bot with no sandbox,
// those another than may ask it wrote.
func (a commentsAs) held(ctx context.Context, n *hubtool.Notice, by string) error {
	item := n.Task
	if item == "" {
		item = n.Page
	}
	if item == "" {
		return nil
	}
	instead, err := a.service.withheld(ctx, a.call, item)
	if err != nil {
		return err
	}
	if instead != "" {
		n.Title, n.Line, n.By.Name = instead, "", ""
		return nil
	}
	if n.Task == "" || n.Line == "" {
		return nil
	}
	open, err := a.service.open(ctx, a.call)
	if err != nil || !open {
		return err
	}
	askers, err := a.service.askersOf(ctx, a.call, n.Task)
	if err == nil && !mayAsk(a.call, askers, by) {
		n.Line = waiting
	}
	return err
}

// ReadNotices implements hubtool.Notices.
func (a commentsAs) ReadNotices(ctx context.Context, ids []string) error {
	return a.comments.ReadNotices(ctx, a.call.Bot, ids)
}

// reach is whom a comment newly brings into a conversation: by
// mentions, and as the participants a mail to them goes to.
type reach struct {
	mentions, participants []string
	held                   bool
}

// reached holds a comment that brings someone into its conversation to
// the check of the bot's mail to them. The owner never waits for their
// own approval, and in their own chat they asked for it. On the owner's
// page any other reply that tells someone counts to the bot's hourly
// limit of mail as one; an organization's platform tells of its own.
func (a commentsAs) reached(ctx context.Context, d hubtool.CommentDraft) (reach, error) {
	out := reach{mentions: d.Brings}
	if len(out.mentions) == 0 {
		var err error
		if !a.limited && d.Told {
			// Nothing but the limit refuses what goes to the owner, and
			// whom a reply tells is in the conversation already.
			_, err = a.service.messages.ReachInTask(ctx, a.call.Bot, a.call.Task, participant.OwnerID)
		}
		return out, err
	}
	var err error
	if out.participants, err = a.participants(ctx, out.mentions); err != nil {
		return out, err
	}
	owners, err := a.service.messages.OwnersChat(ctx, a.call.Bot, a.call.Task)
	if err != nil {
		return out, err
	}
	for _, to := range out.participants {
		held, err := a.service.messages.ReachInTask(ctx, a.call.Bot, a.call.Task, to)
		if err != nil {
			return out, err
		}
		out.held = out.held || held && !owners && to != participant.OwnerID
	}
	return out, nil
}

// participants answers whom mail to those mentioned goes to: the one
// that stands for a registered bot's organization, or each of them.
func (a commentsAs) participants(ctx context.Context, mentions []string) ([]string, error) {
	if a.limited {
		if a.service.channels == nil {
			return nil, errNoChannel
		}
		to, err := a.service.channels(ctx, a.call.Bot)
		return []string{to}, err
	}
	for _, who := range mentions {
		if who == participant.OwnerID {
			continue
		}
		registered, err := a.service.isRestricted(ctx, who)
		if err != nil {
			return nil, err
		}
		if registered {
			return nil, errNotHere
		}
	}
	return mentions, nil
}

// hold keeps d for the owner, where the page would take it now, and
// answers errHeld.
func (a commentsAs) hold(ctx context.Context, on document.CommentedPage, d document.CommentDraft, r reach) error {
	if a.service.held == nil {
		return errNoHeld
	}
	title, err := a.comments.Title(ctx, a.call.Bot, on.Page)
	if err != nil {
		return err
	}
	if d.Place != nil {
		blocks, err := a.comments.Blocks(ctx, a.call.Bot, on.Page)
		if err != nil {
			return err
		}
		if d.Place, err = pinned(blocks, *d.Place); err != nil {
			return err
		}
	}
	k := keptTask{
		HeldTask: HeldTask{Bot: a.call.Bot, Organization: a.limited, Page: on.Page, Title: title, Scope: ScopeRecipient},
		Comment:  &keptComment{Body: d.Body, Thread: d.Thread, Place: d.Place, Mentions: r.mentions, Reached: r.participants},
	}
	if a.limited {
		k.Scope = ScopeOrganization
	}
	if _, err := a.service.held.hold(ctx, a.call.Task, k); err != nil {
		return err
	}
	return errHeld
}

// pinned is the place d with the text that stands on each side of its
// words, so that the same words elsewhere are not taken for them later.
// It refuses one blocks do not hold, or hold more than once.
func pinned(blocks []document.CommentBlock, d document.CommentPlaceDraft) (*document.CommentPlaceDraft, error) {
	hint := cowork.Hint{}
	if d.Block != "" {
		within, ok := document.BlockSpan(blocks, d.Block)
		if !ok {
			return nil, document.ErrPlaceGone
		}
		hint.Within = &within
	}
	_, q, err := cowork.Pin(bodyOf(blocks), cowork.Quote{Text: d.Quote, Before: d.Before, After: d.After}, hint)
	if errors.Is(err, cowork.ErrPlaceGone) {
		return nil, document.ErrPlaceGone
	}
	if err != nil {
		return nil, err
	}
	d.Before, d.After = q.Before, q.After
	return &d, nil
}

// stands says whether body still holds the words of the pinned place d
// between the same sides. A side shorter than what is kept of one ended
// where the page did, and the page still ends there.
func stands(body string, d document.CommentPlaceDraft) bool {
	// A side is a unit short where a character would have been cut.
	short := func(side string) bool { return len(utf16.Encode([]rune(side))) < cowork.ContextUnits-1 }
	words := d.Before + d.Quote + d.After
	switch first, last := short(d.Before), short(d.After); {
	case first && last:
		return body == words
	case first:
		return strings.HasPrefix(body, words)
	case last:
		return strings.HasSuffix(body, words)
	}
	return strings.Contains(body, words)
}

func bodyOf(blocks []document.CommentBlock) string {
	lines := make([]string, 0, len(blocks))
	for _, b := range blocks {
		lines = append(lines, b.Text)
	}
	return strings.Join(lines, "\n")
}
