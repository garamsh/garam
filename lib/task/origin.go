package task

import (
	"regexp"
	"slices"
	"strings"

	"github.com/garamsh/garam/lib/errorx"
)

// ErrOrigin refuses what is no origin.
var ErrOrigin = errorx.NewWithCode(errorx.KindInvalidArgument, "task.origin",
	"an origin names a message, a mail, a comment or a page", nil)

// OriginKind is what a task was made from.
type OriginKind string

// The kinds of origin.
const (
	// OriginChat is a message of a chat.
	OriginChat OriginKind = "chat"
	// OriginMail is a mail between a member and a bot.
	OriginMail OriginKind = "mail"
	// OriginOrgMail is a mail an administrator sent to every member.
	OriginOrgMail OriginKind = "org-mail"
	// OriginRoom is a message of a chat room page.
	OriginRoom OriginKind = "room"
	// OriginComment is a comment on a page.
	OriginComment OriginKind = "comment"
	// OriginPage is a page, or one block of it.
	OriginPage OriginKind = "page"
)

// onPage are the kinds of origin a page holds.
var onPage = []OriginKind{OriginRoom, OriginComment, OriginPage}

// Origin is what a task was made from, by ID and never by its words. Its
// keeper checks that whoever makes the task may read it.
type Origin struct {
	Kind OriginKind
	// Page is the page that holds it, for a room's message, a comment, a
	// page and a block.
	Page string
	// ID is the message's, the mail's, the comment's or the block's, and
	// empty for a whole page.
	ID string
}

var originID = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,100}$`)

// ParseOrigin reads the text an origin is kept as: `chat/<id>`,
// `mail/<id>`, `org-mail/<id>`, `room/<page>/<id>`,
// `comment/<page>/<id>`, `page/<page>` or `page/<page>/<block>`.
func ParseOrigin(s string) (Origin, error) {
	parts := strings.Split(s, "/")
	for _, id := range parts[1:] {
		if !originID.MatchString(id) {
			return Origin{}, ErrOrigin
		}
	}
	o := Origin{Kind: OriginKind(parts[0])}
	switch {
	case len(parts) == 2 && slices.Contains([]OriginKind{OriginChat, OriginMail, OriginOrgMail}, o.Kind):
		o.ID = parts[1]
	case len(parts) == 2 && o.Kind == OriginPage:
		o.Page = parts[1]
	case len(parts) == 3 && slices.Contains(onPage, o.Kind):
		o.Page, o.ID = parts[1], parts[2]
	default:
		return Origin{}, ErrOrigin
	}
	return o, nil
}

// String is the text [ParseOrigin] reads.
func (o Origin) String() string {
	parts := []string{string(o.Kind)}
	for _, id := range []string{o.Page, o.ID} {
		if id != "" {
			parts = append(parts, id)
		}
	}
	return strings.Join(parts, "/")
}
