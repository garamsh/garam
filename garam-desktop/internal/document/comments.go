package document

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

// The comments of a Cowork page (ADR-0379), in the JSON of the
// platform's comment operations, so an organization's page, one shared
// with the person and a page of this PC answer alike.

// CommentedPage names a page whose comments are read and written: one
// shared with the person by Share, one of the organization Space by
// Page, and where both are empty the person's own page Page.
type CommentedPage struct {
	Space string `json:"space,omitempty"`
	Page  string `json:"page,omitempty"`
	Share string `json:"share,omitempty"`
	// Unshared says, of a conversation of the person's own page, whether
	// this PC alone holds it, as its thread was answered. Reading or
	// writing one without it is refused.
	Unshared *bool `json:"unshared,omitempty"`
}

// Comment is one thing said about a page. Thread is the conversation it
// is in, by its first comment's ID.
type Comment struct {
	ID     string `json:"id"`
	Thread string `json:"thread,omitempty"`
	Author string `json:"author"`
	Name   string `json:"name"`
	Bot    bool   `json:"bot"`
	// For is the assignee whose errand the bot that wrote it was on.
	For *CommentPerson `json:"for,omitempty"`
	// Look is that bot's, as it was when it was picked (ADR-0403).
	Look     *BotLook   `json:"look,omitempty"`
	Body     string     `json:"body"`
	At       time.Time  `json:"at"`
	EditedAt *time.Time `json:"editedAt,omitempty"`
	// Deleted marks the first comment of a conversation that was deleted
	// and still has replies.
	Deleted  bool               `json:"deleted,omitempty"`
	Resolved *CommentResolution `json:"resolved,omitempty"`
	// Unreached is whom it mentions that may not read the page.
	Unreached []string `json:"unreached,omitempty"`
	// Unshared is set on an answer to a new comment or reply that this PC
	// alone holds.
	Unshared bool `json:"unshared,omitempty"`
}

// CommentResolution is who resolved a conversation and when.
type CommentResolution struct {
	By CommentPerson `json:"by"`
	At time.Time     `json:"at"`
}

// CommentPerson is a person or bot by ID, with a name where one is
// kept.
type CommentPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Bot  bool   `json:"bot"`
	// Look is that of a bot on an errand, as it was when the bot was
	// picked, nil on any other (ADR-0403).
	Look *BotLook `json:"look,omitempty"`
}

// CommentPlace is the words a conversation is on. Without Start they
// are gone from the body.
type CommentPlace struct {
	Quote string `json:"quote"`
	Start *int   `json:"start,omitempty"`
	End   *int   `json:"end,omitempty"`
	Block string `json:"block,omitempty"`
}

// CommentThread is one conversation; without a Place it is about the
// page as a whole.
type CommentThread struct {
	ID     string        `json:"id"`
	First  Comment       `json:"first"`
	Count  int           `json:"count"`
	LastAt time.Time     `json:"lastAt"`
	Place  *CommentPlace `json:"place,omitempty"`
	// Unshared marks one of the person's own page that this PC alone
	// holds.
	Unshared bool `json:"unshared"`
}

// CopiedThread is a conversation as it was read from a page's shared
// copy, with everything said in it.
type CopiedThread struct {
	Thread   CommentThread
	Comments []Comment
}

// CommentList is one page of a page's conversations. Threads is nil
// from a server that does not answer conversations. Version is the
// page's whose body the places are in, and Revision moves with every
// comment.
type CommentList struct {
	Threads  []CommentThread `json:"threads"`
	Comments []Comment       `json:"comments"`
	Version  int             `json:"version"`
	Revision int64           `json:"revision"`
	Next     string          `json:"nextPageToken,omitempty"`
	// CopyUnread is set where the shared copy of the person's own page
	// could not be read, and what is answered is this PC's alone.
	CopyUnread *Unread `json:"copyUnread,omitempty"`
	// OwnUnread is set where the comments this PC keeps do not open, and
	// what is answered is the copy's alone.
	OwnUnread *Unread `json:"ownUnread,omitempty"`
}

// Unread says why a part of a list is missing: the refusal's code, the
// account to sign in as where that is why, and its status as an error
// carries it, 0 for a server not reached.
type Unread struct {
	Code    string `json:"code,omitempty"`
	Account string `json:"account,omitempty"`
	Status  *int   `json:"status,omitempty"`
}

// CommentQuery picks what a list of comments answers: the open
// conversations or the resolved ones, or the one Thread with everything
// said in it.
type CommentQuery struct {
	Thread   string `json:"thread,omitempty"`
	Resolved bool   `json:"resolved,omitempty"`
	After    string `json:"after,omitempty"`
}

// CommentPlaceDraft is the words a new conversation is on. A screen
// says At, where they start in the body of Version; whoever sees no
// offsets says more of the text beside them.
type CommentPlaceDraft struct {
	Quote   string `json:"quote"`
	Before  string `json:"before,omitempty"`
	After   string `json:"after,omitempty"`
	Block   string `json:"block,omitempty"`
	Version int    `json:"version,omitempty"`
	At      *int   `json:"at,omitempty"`
}

// CommentDraft is a comment to be made: a reply in Thread, or the first
// of a conversation on Place or on the page as a whole.
type CommentDraft struct {
	Body   string             `json:"body"`
	Thread string             `json:"thread,omitempty"`
	Place  *CommentPlaceDraft `json:"place,omitempty"`
	// Key is the ID a comment on this PC takes, so that one is made once
	// however often it is asked for; empty for a new one. It is sent
	// nowhere.
	Key string `json:"-"`
}

// CommentBlock is one line of a page's body, which a bot names to say
// which of the same words it means.
type CommentBlock struct{ ID, Text string }

// CommentBlocks are the lines of body, a personal page's at version. An
// ID names the line at that version, so it says the same words after an
// edit.
func CommentBlocks(version int, body string) []CommentBlock {
	lines := strings.Split(body, "\n")
	out := make([]CommentBlock, 0, len(lines))
	for i, line := range lines {
		out = append(out, CommentBlock{ID: fmt.Sprintf("%d:%d", version, i+1), Text: line})
	}
	return out
}

// BlockVersion is the version of the page the block id names a line
// of.
func BlockVersion(id string) (int, bool) {
	version, _, ok := strings.Cut(id, ":")
	n, err := strconv.Atoi(version)
	return n, ok && err == nil && n > 0
}

// BlockSpan is where the block id is in the body blocks are the lines
// of.
func BlockSpan(blocks []CommentBlock, id string) (cowork.Span, bool) {
	at := 0
	for _, b := range blocks {
		end := at + len(utf16.Encode([]rune(b.Text)))
		if b.ID == id {
			return cowork.Span{Start: at, End: end}, true
		}
		at = end + 1
	}
	return cowork.Span{}, false
}

// CommentChange is a comment's new words, or whether its conversation
// is resolved: one of the two.
type CommentChange struct {
	Body     *string `json:"body,omitempty"`
	Resolved *bool   `json:"resolved,omitempty"`
}

// CommentsState is how many conversations of a page are open, and a
// revision that moves with every comment.
type CommentsState struct {
	Open     int   `json:"open"`
	Revision int64 `json:"revision"`
}

// CarriedPlace is where at, a place with its offsets in from, stands in
// to, and what is kept of its words: the quote as it was answered, with
// the text that stands beside them in from.
func CarriedPlace(from, to string, at CommentPlace) (cowork.Span, cowork.Quote) {
	b := utf16.Encode([]rune(from))
	span := cowork.Span{Start: min(max(*at.Start, 0), len(b))}
	span.End = min(max(*at.End, span.Start), len(b))
	quote := cowork.Quote{Text: at.Quote}
	// Pin reads the sides of the words standing there, which may have
	// been edited since the conversation began.
	held := cowork.Quote{Text: string(utf16.Decode(b[span.Start:span.End]))}
	if _, read, err := cowork.Pin(from, held, cowork.Hint{At: &span.Start}); err == nil {
		quote, quote.Text = read, at.Quote
	}
	return cowork.Carry(span, Runs(from, to)), quote
}

// Coded says whether err carries the code, as a refusal of the
// platform does.
func Coded(err error, code string) bool {
	got, _, ok := errorx.CodeOf(err)
	return ok && got == code
}

// The codes of the refusals that are told apart.
const (
	CodeUnknownComment  = "cowork.unknown_comment"
	CodeDamagedComments = "cowork.comments_damaged"
	CodeCopyMissing     = "cowork.copy_missing"
	CodeOtherAccount    = "cowork.other_account"
	CodeCopyComments    = "cowork.copy_comments"
	// CodeUnsupported is a server without the route asked.
	CodeUnsupported = "server.unsupported"
)

// ErrUnsupported is a server without the route asked.
var ErrUnsupported = errorx.NewWithCode(errorx.KindUnknown, CodeUnsupported,
	"the server does not have this yet", nil)

// The refusals of a comment, under the platform's codes (ADR-0379).
var (
	ErrUnknownComment = errorx.NewWithCode(errorx.KindNotFound, CodeUnknownComment,
		"there is no such comment on this page", nil)
	ErrCommentAuthor = errorx.NewWithCode(errorx.KindPermissionDenied, "cowork.comment_author",
		"a comment is its writer's to change", nil)
	ErrThreadResolved = errorx.NewWithCode(errorx.KindFailedPrecondition, "cowork.thread_resolved",
		"the conversation is resolved: reopen it first", nil)
	ErrThread = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.thread",
		"this comment began no conversation", nil)
	ErrThreads = errorx.NewWithCode(errorx.KindResourceExhausted, "cowork.threads",
		"the page holds as many comments as it can", nil)
	// ErrPlaceGone is cowork.ErrPlaceGone as the platform answers it,
	// with 409, so the screen reads the page again.
	ErrPlaceGone = errorx.WrapWithCode(cowork.ErrPlaceGone, "cowork.place_gone",
		"the page does not hold those words there: read it again", nil, errorx.KindFailedPrecondition)
	// ErrCommentsReadable refuses setting aside comments that open.
	ErrCommentsReadable = errorx.NewWithCode(errorx.KindFailedPrecondition, "cowork.comments_readable",
		"the page's comments open, so they stay", nil)
	// ErrShareKept refuses forgetting a share whose copy is there.
	ErrShareKept = errorx.NewWithCode(errorx.KindFailedPrecondition, "cowork.share_kept",
		"the page's copy is there: end the sharing instead", nil)
	// ErrCopyComments refuses deleting a copy over an older revision of
	// its comments than the latest.
	ErrCopyComments = errorx.NewWithCode(errorx.KindFailedPrecondition, CodeCopyComments,
		"something was said on the shared page since this PC read it", nil)
)
