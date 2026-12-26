package hubtool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/garamsh/garam/bot/api/tasktool"
)

// CommentedPage names a page whose comments are read and written.
type CommentedPage struct {
	Page string
	// Unshared says, of a conversation of the owner's own page, whether their PC alone holds it.
	Unshared *bool
}

// Comment is one thing said about a page. Thread is the conversation it is in, by its first comment's ID.
type Comment struct {
	ID, Thread string
	By         tasktool.Person
	Body       string
	At         time.Time
	Edited     bool
	// Deleted marks a conversation's first comment that was deleted and still has replies.
	Deleted bool
	// ResolvedBy is who resolved the conversation it began.
	ResolvedBy *tasktool.Person
	// Unreached are whom a new comment mentions that may not read the page.
	Unreached []string
	// Unshared is set on a new comment the owner's PC alone holds.
	Unshared bool
}

// Words are those of a page a conversation is on. Lost says they are gone from the page.
type Words struct {
	Quote string
	Lost  bool
}

// Thread is one conversation; without a Place it is about the page as a whole.
type Thread struct {
	ID     string
	First  Comment
	Count  int
	LastAt time.Time
	Place  *Words
	// Unshared marks one of the owner's own page that their PC alone holds.
	Unshared bool
}

// CommentList is one page of a page's conversations, or of the comments of one.
type CommentList struct {
	Threads  []Thread
	Comments []Comment
	Next     string
	// Unread says which part of the list could not be read, empty for none.
	Unread string
}

// CommentQuery picks what a list answers: the open conversations or the resolved ones, or the one Thread with
// everything said in it.
type CommentQuery struct {
	Thread   string
	Resolved bool
	After    string
}

// PlaceDraft is the words a new conversation is on, and what tells them from the same words elsewhere.
type PlaceDraft struct {
	Quote  string `json:"quote"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	Block  string `json:"block,omitempty"`
}

// CommentDraft is a comment to be made.
type CommentDraft struct {
	Body   string      `json:"body"`
	Thread string      `json:"thread,omitempty"`
	Place  *PlaceDraft `json:"place,omitempty"`
	// Mentions are whom it mentions besides the bot, and Brings those of them who have not written in its
	// conversation: it reaches them as a message does. Told says that anyone else wrote there.
	Mentions []string `json:"-"`
	Brings   []string `json:"-"`
	Told     bool     `json:"-"`
}

// Block is one line of a page's body, which a bot names to say which of the same words it means.
type Block struct{ ID, Text string }

// Notice is what a change to a page or a comment on it tells the bot.
type Notice struct {
	ID, Kind, Title       string
	Page, Comment, Thread string
	// Share names a page someone shared with the bot, which its tools do not open.
	Share    string
	Unshared *bool
	By       tasktool.Person
	At       time.Time
	Read     bool
}

// Comments is what is said about the pages of a Cowork as one bot reads and writes it.
type Comments interface {
	// Personal says the pages are the owner's own, whose conversations have a side, and not an organization's.
	Personal() bool
	Self(ctx context.Context) (string, error)
	// Title answers the page's, where the bot may read what is said about it.
	Title(ctx context.Context, page string) (string, error)
	List(ctx context.Context, on CommentedPage, q CommentQuery) (CommentList, error)
	Blocks(ctx context.Context, page string) ([]Block, error)
	// Add answers ErrUnsure where no answer says whether it was made.
	Add(ctx context.Context, on CommentedPage, d CommentDraft) (Comment, error)
	// Resolve resolves the conversation id, or reopens it.
	Resolve(ctx context.Context, on CommentedPage, id string, resolved bool) error
	// Notices answers the latest first, and whether there are more.
	Notices(ctx context.Context, unread bool) (notices []Notice, more bool, err error)
	ReadNotices(ctx context.Context, ids []string) error
}

// commentCall is one call of a comment tool.
type commentCall struct {
	comments  Comments
	arguments json.RawMessage
}

func (a commentCall) do(ctx context.Context, name string) (Answer, error) {
	switch name {
	case ListComments:
		return a.list(ctx)
	case CommentOnPage:
		return a.add(ctx)
	case ResolveConversation:
		return a.resolve(ctx)
	}
	return a.markRead(ctx)
}

// in names the conversation thread of page, whose side a page of the owner's own needs said.
func (a commentCall) in(page, thread string, unshared *bool) (CommentedPage, error) {
	if !a.comments.Personal() {
		return CommentedPage{Page: page}, nil
	}
	if thread != "" && unshared == nil {
		return CommentedPage{}, errWhichSide
	}
	return CommentedPage{Page: page, Unshared: unshared}, nil
}

// How much of what is said one answer shows, so that it fits in what
// the daemon carries.
const (
	threadsShown  = 30
	commentsShown = 40
	// startRunes is how much of a conversation's first comment a list
	// shows.
	startRunes = 600
	// pagesRead is how many pages of a list are read for one answer.
	pagesRead = 20
)

// read answers every page of the list q asks for, up to pagesRead of
// them, and whether there is more.
func (a commentCall) read(ctx context.Context, on CommentedPage, q CommentQuery) (CommentList, bool, error) {
	out, err := a.comments.List(ctx, on, q)
	if err != nil {
		return CommentList{}, false, err
	}
	for range pagesRead - 1 {
		if out.Next == "" {
			break
		}
		q.After = out.Next
		more, err := a.comments.List(ctx, on, q)
		if err != nil {
			return CommentList{}, false, err
		}
		for _, t := range more.Threads {
			if !slices.ContainsFunc(out.Threads, func(had Thread) bool { return had.ID == t.ID }) {
				out.Threads = append(out.Threads, t)
			}
		}
		out.Comments, out.Next = append(out.Comments, more.Comments...), more.Next
	}
	slices.SortStableFunc(out.Threads, func(a, b Thread) int { return b.LastAt.Compare(a.LastAt) })
	return out, out.Next != "", nil
}

// The facts of what is said, apart from every word somebody wrote.
type (
	whoFact struct {
		ID  string `json:"id"`
		Bot bool   `json:"bot"`
	}
	threadFact struct {
		ID string `json:"id"`
		// Unshared is absent where the page is an organization's.
		Unshared *bool     `json:"unshared,omitempty"`
		State    string    `json:"state"`
		By       whoFact   `json:"by"`
		At       time.Time `json:"at"`
		Comments int       `json:"comments"`
		LastAt   time.Time `json:"lastAt"`
		// On is page for the page as a whole, words, or lost where the
		// words are gone from the page.
		On         string   `json:"on"`
		ResolvedBy *whoFact `json:"resolvedBy,omitempty"`
		// Cut says the first comment is longer than what is shown.
		Cut bool `json:"cut,omitempty"`
	}
	commentFact struct {
		ID      string    `json:"id"`
		By      whoFact   `json:"by"`
		At      time.Time `json:"at"`
		Edited  bool      `json:"edited,omitempty"`
		Deleted bool      `json:"deleted,omitempty"`
	}
	// saidMaterial is one thing somebody wrote, quoted: a title, the
	// words a conversation is on, a comment or a name. Of is the comment
	// or the person it is of.
	saidMaterial struct {
		What     string            `json:"what"`
		Of       string            `json:"of,omitempty"`
		By       string            `json:"by,omitempty"`
		Standing tasktool.Standing `json:"standing"`
		Text     string            `json:"text"`
	}
)

// said is the material of one answer.
type said struct {
	personal bool
	all      []saidMaterial
}

func (m *said) add(what, of string, by tasktool.Person, text string) {
	if text == "" {
		return
	}
	if by.Standing == "" {
		by.Standing = tasktool.StandingUnknown
	}
	m.all = append(m.all, saidMaterial{What: what, Of: of, By: by.ID, Standing: by.Standing, Text: tasktool.Quote(text)})
}

// anyone is a writer of a page that is not named.
func (m *said) anyone() tasktool.Person {
	if m.personal {
		return tasktool.Person{Standing: tasktool.StandingUnknown}
	}
	return tasktool.Person{Standing: tasktool.StandingInOrg}
}

func (m *said) name(by tasktool.Person) {
	if !slices.ContainsFunc(m.all, func(one saidMaterial) bool { return one.What == "name" && one.Of == by.ID }) {
		m.add("name", by.ID, by, by.Name)
	}
}

func whoOf(p tasktool.Person) whoFact { return whoFact{ID: p.ID, Bot: p.Bot} }

func (m *said) thread(t Thread) threadFact {
	f := threadFact{
		ID: t.ID, State: "open", By: whoOf(t.First.By), At: t.First.At, Comments: t.Count, LastAt: t.LastAt, On: "page",
	}
	if m.personal {
		f.Unshared = &t.Unshared
	}
	if by := t.First.ResolvedBy; by != nil {
		who := whoOf(*by)
		f.State, f.ResolvedBy = "resolved", &who
	}
	if t.Place != nil {
		f.On = "words"
		if t.Place.Lost {
			f.On = "lost"
		}
		// Any writer of the page may have written them.
		m.add("words", t.ID, m.anyone(), t.Place.Quote)
	}
	return f
}

type listCommentsArguments struct {
	Page        string `json:"page"`
	Thread      string `json:"thread"`
	Unshared    *bool  `json:"unshared"`
	Resolved    bool   `json:"resolved"`
	After       string `json:"after"`
	EarlierThan string `json:"earlierThan"`
}

func (a commentCall) list(ctx context.Context) (Answer, error) {
	var args listCommentsArguments
	if err := tasktool.Decode(a.arguments, &args); err != nil {
		return Answer{}, err
	}
	on, err := a.in(args.Page, args.Thread, args.Unshared)
	if err != nil {
		return Answer{}, err
	}
	title, err := a.comments.Title(ctx, args.Page)
	if err != nil {
		return Answer{}, err
	}
	all, more, err := a.read(ctx, on, CommentQuery{Thread: args.Thread, Resolved: args.Resolved && args.Thread == ""})
	if err != nil {
		return Answer{}, err
	}
	m := &said{personal: a.comments.Personal()}
	m.add("title", args.Page, m.anyone(), title)
	if args.Thread != "" {
		return m.whole(args, all, more)
	}
	from := 0
	if args.After != "" {
		i := slices.IndexFunc(all.Threads, func(t Thread) bool { return t.ID == args.After })
		if i < 0 {
			return Answer{}, errors.New("the list has moved since: read it again without after")
		}
		from = i + 1
	}
	shown := all.Threads[from:min(from+threadsShown, len(all.Threads))]
	threads := []threadFact{}
	for _, t := range shown {
		f := m.thread(t)
		start := []rune(t.First.Body)
		if f.Cut = len(start) > startRunes; f.Cut {
			start = append(start[:startRunes:startRunes], '…')
		}
		m.add("comment", t.ID, t.First.By, string(start))
		m.name(t.First.By)
		threads = append(threads, f)
	}
	out := struct {
		Page          string         `json:"page"`
		Conversations []threadFact   `json:"conversations"`
		Next          string         `json:"next,omitempty"`
		More          bool           `json:"more,omitempty"`
		Unread        string         `json:"unread,omitempty"`
		Material      []saidMaterial `json:"material"`
		Note          string         `json:"note"`
	}{Page: args.Page, Conversations: threads, More: more, Unread: all.Unread, Material: m.all, Note: tasktool.Note}
	if from+len(shown) < len(all.Threads) {
		out.Next, out.More = shown[len(shown)-1].ID, true
	}
	return once(out)
}

// whole answers one conversation with the latest of what was said in
// it, or of what was before a comment.
func (m *said) whole(args listCommentsArguments, all CommentList, more bool) (Answer, error) {
	i := slices.IndexFunc(all.Threads, func(t Thread) bool { return t.ID == args.Thread })
	if i < 0 {
		return Answer{}, ErrUnknownComment
	}
	t := all.Threads[i]
	comments := slices.DeleteFunc(all.Comments, func(c Comment) bool { return c.Thread != "" && c.Thread != t.ID })
	if args.EarlierThan != "" {
		at := slices.IndexFunc(comments, func(c Comment) bool { return c.ID == args.EarlierThan })
		if at < 0 {
			return Answer{}, ErrUnknownComment
		}
		comments = comments[:at]
	}
	earlier := max(len(comments)-commentsShown, 0)
	thread := m.thread(t)
	facts := []commentFact{}
	for _, c := range comments[earlier:] {
		facts = append(facts, commentFact{ID: c.ID, By: whoOf(c.By), At: c.At, Edited: c.Edited, Deleted: c.Deleted})
		m.add("comment", c.ID, c.By, c.Body)
		m.name(c.By)
	}
	return once(struct {
		Page         string         `json:"page"`
		Conversation threadFact     `json:"conversation"`
		Said         []commentFact  `json:"said"`
		Earlier      int            `json:"earlier,omitempty"`
		More         bool           `json:"more,omitempty"`
		Material     []saidMaterial `json:"material"`
		Note         string         `json:"note"`
	}{args.Page, thread, facts, earlier, more, m.all, tasktool.Note})
}

type commentArguments struct {
	Page     string `json:"page"`
	Text     string `json:"text"`
	Thread   string `json:"thread"`
	Unshared *bool  `json:"unshared"`
	Quote    string `json:"quote"`
	Before   string `json:"before"`
	After    string `json:"after"`
	Block    string `json:"block"`
}

// commented is what a comment is answered.
type commented struct {
	ID       string `json:"id"`
	Thread   string `json:"thread"`
	Unshared *bool  `json:"unshared,omitempty"`
	// Unreached are whom it mentions that may not read the page.
	Unreached []string `json:"unreached,omitempty"`
	Note      string   `json:"note,omitempty"`
}

func (a commentCall) add(ctx context.Context) (Answer, error) {
	var args commentArguments
	if err := tasktool.Decode(a.arguments, &args); err != nil {
		return Answer{}, err
	}
	if args.Quote == "" && args.Before+args.After+args.Block != "" {
		return Answer{}, fmt.Errorf("%w: before, after and block go with quote", tasktool.ErrArguments)
	}
	if args.Quote != "" && args.Thread != "" {
		return Answer{}, fmt.Errorf("%w: a reply goes in a thread, and a quote begins one", tasktool.ErrArguments)
	}
	on, err := a.in(args.Page, args.Thread, args.Unshared)
	if err != nil {
		return Answer{}, err
	}
	if args.Thread != "" && on.Unshared != nil && !*on.Unshared {
		return Answer{}, ErrOnCopy
	}
	if args.Thread == "" {
		on.Unshared = nil
	}
	d := CommentDraft{Body: args.Text, Thread: args.Thread}
	if args.Quote != "" {
		d.Place = &PlaceDraft{Quote: args.Quote, Before: args.Before, After: args.After, Block: args.Block}
	}
	if !isComment(d.Body) {
		return Answer{}, ErrComment
	}
	if err := a.mentioned(ctx, on, &d); err != nil {
		return Answer{}, err
	}
	c, err := a.comments.Add(ctx, on, d)
	if errors.Is(err, ErrRepeated) {
		return Answer{}, a.repeated(ctx, on.Page, args.Quote)
	}
	if err != nil {
		return Answer{}, unsettled(err, "list the comments")
	}
	out := commented{ID: c.ID, Thread: c.Thread, Unreached: c.Unreached}
	if out.Thread == "" {
		out.Thread = c.ID
	}
	if a.comments.Personal() {
		out.Unshared = &c.Unshared
	}
	if len(out.Unreached) > 0 {
		out.Note = "those in unreached may not read the page, so they are told nothing"
	}
	return structured(out)
}

// maxCommentBytes is the longest a comment is.
const maxCommentBytes = 8 << 10

func isComment(s string) bool {
	return strings.TrimSpace(s) != "" && len(s) <= maxCommentBytes && utf8.ValidString(s) &&
		!strings.ContainsFunc(s, func(r rune) bool { return r < ' ' && r != '\t' && r != '\n' && r != '\r' || r == 0x7f })
}

// mentioned fills whom d mentions and whom of them it brings into its conversation. An organization's
// conversation is read only where that says who is new to it: garam tells the rest of its own.
func (a commentCall) mentioned(ctx context.Context, on CommentedPage, d *CommentDraft) error {
	self, err := a.comments.Self(ctx)
	if err != nil {
		return err
	}
	for _, who := range Mentions(d.Body) {
		if who != self {
			d.Mentions = append(d.Mentions, who)
		}
	}
	there := []string{}
	if d.Thread != "" && (a.comments.Personal() || len(d.Mentions) > 0) {
		all, _, err := a.read(ctx, on, CommentQuery{Thread: d.Thread})
		if err != nil {
			return err
		}
		if len(all.Threads) == 0 {
			return ErrUnknownComment
		}
		if all.Threads[0].First.ResolvedBy != nil {
			return ErrThreadResolved
		}
		for _, c := range all.Comments {
			if !c.Deleted && c.By.ID != self {
				there, d.Told = append(there, c.By.ID), true
			}
		}
	}
	for _, who := range d.Mentions {
		if !slices.Contains(there, who) {
			d.Brings = append(d.Brings, who)
		}
	}
	return nil
}

func bodyOf(blocks []Block) string {
	lines := make([]string, 0, len(blocks))
	for _, b := range blocks {
		lines = append(lines, b.Text)
	}
	return strings.Join(lines, "\n")
}

const (
	// blocksShown is how many of the lines that hold a repeated quote a
	// refusal names, and blockRunes how much of each it shows.
	blocksShown = 10
	blockRunes  = 200
)

// repeated is ErrRepeated, a quote the page holds more than once, with the
// lines it starts in, so the bot can name the one it means.
func (a commentCall) repeated(ctx context.Context, page, quote string) error {
	blocks, err := a.comments.Blocks(ctx, page)
	if err != nil {
		return fmt.Errorf("%w (the page's lines could not be read now)", ErrRepeated)
	}
	var b strings.Builder
	body, at, shown := bodyOf(blocks), 0, 0
	for _, one := range blocks {
		end := at + len(one.Text)
		i := strings.Index(body[at:], quote)
		starts := i >= 0 && at+i <= end
		at = end + 1
		if !starts {
			continue
		}
		if shown++; shown > blocksShown {
			b.WriteString("\n\n(It starts in more lines than these.)")
			break
		}
		line := []rune(one.Text)
		if len(line) > blockRunes {
			line = append(line[:blockRunes:blockRunes], '…')
		}
		fmt.Fprintf(&b, "\n\nmaterial: block %s\n%s", oneLine(one.ID), tasktool.Quote(string(line)))
	}
	return fmt.Errorf("%w. It starts in these lines:%s\n\n%s", ErrRepeated, b.String(), tasktool.Note)
}

type resolveArguments struct {
	Page     string `json:"page"`
	Thread   string `json:"thread"`
	Unshared *bool  `json:"unshared"`
	Reopen   bool   `json:"reopen"`
}

func (a commentCall) resolve(ctx context.Context) (Answer, error) {
	var args resolveArguments
	if err := tasktool.Decode(a.arguments, &args); err != nil {
		return Answer{}, err
	}
	if args.Thread == "" {
		return Answer{}, fmt.Errorf("%w: thread is needed", tasktool.ErrArguments)
	}
	on, err := a.in(args.Page, args.Thread, args.Unshared)
	if err != nil {
		return Answer{}, err
	}
	if on.Unshared != nil && !*on.Unshared {
		return Answer{}, ErrOnCopy
	}
	if err := a.comments.Resolve(ctx, on, args.Thread, !args.Reopen); err != nil {
		return Answer{}, unsettled(err, "list the comments")
	}
	state := "resolved"
	if args.Reopen {
		state = "open"
	}
	return structured(map[string]string{"thread": args.Thread, "state": state})
}

type markReadArguments struct {
	IDs []string `json:"ids"`
}

// maxMarked is how many notices one call marks read.
const maxMarked = 100

func (a commentCall) markRead(ctx context.Context) (Answer, error) {
	var args markReadArguments
	if err := tasktool.Decode(a.arguments, &args); err != nil {
		return Answer{}, err
	}
	if len(args.IDs) == 0 || len(args.IDs) > maxMarked {
		return Answer{}, fmt.Errorf("%w: name 1 to %d notices", tasktool.ErrArguments, maxMarked)
	}
	if err := a.comments.ReadNotices(ctx, args.IDs); err != nil {
		return Answer{}, err
	}
	return structured(map[string][]string{"read": args.IDs})
}

// noticeFact is a notice as a bot reads it.
type noticeFact struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Page string `json:"page,omitempty"`
	// Share names a page someone shared with the bot, which its tools do
	// not open.
	Share   string `json:"share,omitempty"`
	Comment string `json:"comment,omitempty"`
	Thread  string `json:"thread,omitempty"`
	// Unshared is the conversation's, on the owner's own page.
	Unshared *bool     `json:"unshared,omitempty"`
	By       whoFact   `json:"by"`
	At       time.Time `json:"at"`
	Read     bool      `json:"read"`
}

// inboxNotices is what an inbox answers beside its mail.
type inboxNotices struct {
	Notices []noticeFact `json:"notices,omitempty"`
	More    bool         `json:"moreNotices,omitempty"`
	// Unread says why the notices are missing.
	Unread   string         `json:"noticesUnread,omitempty"`
	Material []saidMaterial `json:"material,omitempty"`
	Note     string         `json:"note,omitempty"`
}

// noticesOf answers what changes to pages and their comments tell the bot. Its mail is answered without them
// where they cannot be read, and where the place reaches no comments.
func noticesOf(ctx context.Context, comments Comments, unread bool) inboxNotices {
	if comments == nil {
		return inboxNotices{}
	}
	all, more, err := comments.Notices(ctx, unread)
	if err != nil {
		return inboxNotices{Unread: "the notices of the Cowork could not be read now: " + err.Error()}
	}
	out, m := inboxNotices{More: more}, &said{personal: comments.Personal()}
	for _, n := range all {
		out.Notices = append(out.Notices, noticeFact{
			ID: n.ID, Kind: n.Kind, Page: n.Page, Share: n.Share, Comment: n.Comment, Thread: n.Thread,
			Unshared: n.Unshared, By: whoOf(n.By), At: n.At, Read: n.Read,
		})
		m.add("title", n.ID, m.anyone(), n.Title)
		m.name(n.By)
	}
	if out.Material = m.all; len(m.all) > 0 {
		out.Note = tasktool.Note
	}
	return out
}
