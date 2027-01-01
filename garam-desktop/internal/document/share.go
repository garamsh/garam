package document

import (
	"bytes"
	"cmp"
	"html"
	"strings"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// A page is shared with people and bots, an organization's page is
// also published at a public link, and every page exports to Markdown,
// PDF or HTML (platform ADR-0299). A personal page lives on this PC;
// sharing it keeps a copy of that page alone on the platform, which
// this PC brings in step while it is on. These are the shapes the page
// reads for both spaces alike, whose JSON is the platform's.

// ShareRole is what a recipient may do with a shared page, each holding
// what the one before it does: view reads, comment also comments, edit
// also changes the body and manage also shares it. A copy of a personal
// page is shared to comment or edit alone.
type ShareRole string

// The roles of a recipient.
const (
	RoleView    ShareRole = "view"
	RoleComment ShareRole = "comment"
	RoleEdit    ShareRole = "edit"
	RoleManage  ShareRole = "manage"
)

// Share is a page shared with one person or bot.
type Share struct {
	ID        string    `json:"id"`
	Recipient string    `json:"recipient"`
	Name      string    `json:"name"`
	Bot       bool      `json:"bot"`
	Role      ShareRole `json:"role"`
	// PageOnly says it reaches this page and none of the pages under it
	// (ADR-0377).
	PageOnly bool      `json:"pageOnly,omitempty"`
	By       string    `json:"by"`
	At       time.Time `json:"at"`
}

// ShareDraft is one person or bot a page is to be shared with.
type ShareDraft struct {
	Recipient string    `json:"recipient"`
	Role      ShareRole `json:"role"`
	// PageOnly shares this page and none of the pages under it. A list
	// replaces the page's shares, so a share read with it is written with
	// it.
	PageOnly bool `json:"pageOnly,omitempty"`
}

// Recipient is a person or bot a page may be shared with; Org is the
// slug of the organization through which they are reached.
type Recipient struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Bot  bool   `json:"bot"`
	Org  string `json:"org"`
}

// PageManagers is who manages a page of an organization, by their GRNs.
// Partial is set where more might than the platform asked about.
type PageManagers struct {
	Who     []string `json:"who"`
	Partial bool     `json:"partial"`
}

// PageSharing is who a page is shared with and who it may be shared
// with. PublicLink is where an organization's
// published page is read, empty where it is not published. Shared says
// a personal page keeps a copy on the platform, SyncedAt when this PC
// last brought it in step, and Bytes of Limit what the person's copies
// hold.
type PageSharing struct {
	Shares     []Share     `json:"shares"`
	Recipients []Recipient `json:"recipients"`
	PublicLink string      `json:"publicLink,omitempty"`
	Shared     bool        `json:"shared"`
	// ListedOnly is whether only those listed reach an organization's page
	// and what is under it.
	ListedOnly bool `json:"listedOnly,omitempty"`
	// ListedAbove is the ID of the nearest page above that only those
	// listed reach, "" where none does.
	ListedAbove string     `json:"listedAbove,omitempty"`
	SyncedAt    *time.Time `json:"syncedAt,omitempty"`
	Bytes       int64      `json:"bytes"`
	Limit       int64      `json:"limit"`
	// EarlierComments is set by the share that made a personal page's
	// copy where this PC holds comments on the page: the copy is not
	// given them.
	EarlierComments bool `json:"earlierComments,omitempty"`
}

// ExportFormat is a file a page is exported to; a PDF is the HTML the
// page prints.
type ExportFormat string

// The formats a page is exported to.
const (
	ExportMarkdown ExportFormat = "markdown"
	ExportHTML     ExportFormat = "html"
)

// ExportFile is a page as a file the person saves.
type ExportFile struct {
	Name      string `json:"name"`
	MediaType string `json:"mediaType"`
	Content   string `json:"content"`
}

// ErrExportFormat is a format no page is exported to.
var ErrExportFormat = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.export_format",
	"a page is exported to markdown or html", nil)

// ErrNotShareable is a node that is not shared, published or exported.
var ErrNotShareable = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.not_shareable",
	"only a page, a schedule or a to-do outside the trash is shared, published or exported", nil)

// Shareable says whether n is shared and exported: a page, a schedule
// or a to-do outside the trash and the bots' memory.
func Shareable(n Node) error {
	switch n.Type {
	case NodePage, NodeSchedule, NodeTodo:
	default:
		return ErrNotShareable
	}
	if InTrash(n.Path) || InMemory(n.Path) {
		return ErrNotShareable
	}
	return nil
}

// exportStyle is the exported HTML's look, readable on screen and on
// paper alike, as the platform's.
const exportStyle = `body{font-family:system-ui,-apple-system,"Pretendard","Noto Sans KR",sans-serif;` +
	`line-height:1.6;max-width:46rem;margin:2.5rem auto;padding:0 1.5rem;color:#111}` +
	`h1{font-size:2rem;margin:0 0 1.5rem}pre,code{font-family:ui-monospace,monospace}` +
	`pre{background:#f4f4f5;padding:1rem;overflow-x:auto;border-radius:.5rem}` +
	`table{border-collapse:collapse}td,th{border:1px solid #d4d4d8;padding:.25rem .5rem}` +
	`blockquote{border-left:3px solid #d4d4d8;margin:0;padding-left:1rem;color:#52525b}` +
	`@media print{body{margin:0;max-width:none}}`

// Export answers a page named name, whose markdown body is body, as a
// file of format: Markdown is the name as a heading over the body, and
// HTML a whole document of the body rendered and kept to what a
// document shows, so nothing in it runs.
func Export(name, body string, format ExportFormat) (ExportFile, error) {
	switch format {
	case ExportMarkdown:
		text := "# " + name + "\n\n" + strings.TrimLeft(body, "\n")
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		return ExportFile{Name: fileName(name) + ".md", MediaType: "text/markdown", Content: text}, nil
	case ExportHTML:
		var rendered bytes.Buffer
		if err := markdown.Convert([]byte(body), &rendered); err != nil {
			return ExportFile{}, errorx.Wrap(err, "render the page", errorx.KindInternal)
		}
		title := html.EscapeString(name)
		doc := "<!doctype html>\n<html>\n<head>\n<meta charset=\"utf-8\">\n" +
			"<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n" +
			"<title>" + title + "</title>\n<style>" + exportStyle + "</style>\n</head>\n<body>\n<article>\n<h1>" +
			title + "</h1>\n" + shown.Sanitize(rendered.String()) + "</article>\n</body>\n</html>\n"
		return ExportFile{Name: fileName(name) + ".html", MediaType: "text/html", Content: doc}, nil
	}
	return ExportFile{}, ErrExportFormat
}

// fileName is a page's name as a file is named on any system: what a
// file name may not hold becomes "-".
func fileName(name string) string {
	clean := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || r < ' ' {
			return '-'
		}
		return r
	}, name)
	return strings.TrimSpace(clean)
}

// MergeShared carries what a recipient wrote of a shared page, theirs
// over base, the body this PC last sent, onto ours, the page as it is
// now on this PC. It answers false where both changed the same place.
func MergeShared(base, ours, theirs string) (string, bool) {
	if ours == base {
		return theirs, true
	}
	if theirs == base || theirs == ours {
		return ours, true
	}
	return rebase(base, theirs, ours)
}

// SharedCopy is the copy of a personal page the platform keeps while
// it is shared: Version counts its changes, the owner's and its
// recipients' alike, and Editor wrote the latest.
type SharedCopy struct {
	Source    string    `json:"source"`
	Name      string    `json:"name"`
	Body      string    `json:"body"`
	Version   int       `json:"version"`
	Editor    string    `json:"editor"`
	ChangedAt time.Time `json:"changedAt"`
	SyncedAt  time.Time `json:"syncedAt"`
	Shares    []Share   `json:"shares"`
	// CommentsState is nil from a server that does not count them.
	CommentsState *CommentsState `json:"commentsState,omitempty"`
}

// SharedCopies are the person's copies without their bodies, and what
// they hold of the personal limit.
type SharedCopies struct {
	Copies []SharedCopy `json:"copies"`
	Bytes  int64        `json:"bytes"`
	Limit  int64        `json:"limit"`
}

// ErrCopyVersion is a write over a version of a shared copy that is not
// its latest: a recipient wrote since this PC read it.
var ErrCopyVersion = errorx.NewWithCode(errorx.KindAborted, "cowork.copy_version",
	"the shared page changed since this PC read it", nil)

// ShareState is what this PC last sent or took in of a shared personal
// page: the copy's version and the name and body it held then, which
// is the base a recipient's edit is merged against.
type ShareState struct {
	Version int    `json:"version"`
	Name    string `json:"name"`
	Body    string `json:"body"`
	// Account is the GRN of the account that shares the page, and
	// AccountName its nickname. A state kept by an earlier release has
	// neither until that account reads the copy.
	Account     string `json:"account,omitempty"`
	AccountName string `json:"accountName,omitempty"`
}

// ErrOtherAccount is work on a shared page's copy by an account other
// than the one, nicknamed account, that shares it.
func ErrOtherAccount(account string) error {
	return errorx.NewWithCode(errorx.KindFailedPrecondition, CodeOtherAccount,
		"another account shares this page: sign in as "+account, map[string]string{"account": account})
}

// ErrCopyMissing is a page shared by an account this PC did not record,
// whose copy the signed-in account does not have.
var ErrCopyMissing = errorx.NewWithCode(errorx.KindFailedPrecondition, CodeCopyMissing,
	"this account has no copy of the shared page: sign in as the account that shared it", nil)

// CopyName is the name a page titled title goes by where one is
// required, as on its copy: a title may be empty or hold what a name
// may not.
func CopyName(title string) string {
	name := strings.NewReplacer("/", "-", "\t", " ", "\n", " ", "\r", " ").Replace(title)
	name = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(name), ". "))
	if r := []rune(name); len(r) > MaxNameRunes {
		name = strings.TrimSpace(string(r[:MaxNameRunes]))
	}
	return cmp.Or(name, "Untitled")
}

// SharedPage is a page another person shared with this account: an
// organization's page, or the copy of a personal one.
type SharedPage struct {
	Share string     `json:"share"`
	Kind  SharedKind `json:"kind"`
	// Org is the organization's slug and Node the page's ID, each for an
	// organization's page alone.
	Org       string    `json:"org,omitempty"`
	Node      string    `json:"node,omitempty"`
	OwnerName string    `json:"ownerName"`
	Name      string    `json:"name"`
	Body      string    `json:"body,omitempty"`
	ChangedAt time.Time `json:"changedAt"`
	// Version is what an edit is written over.
	Version       int            `json:"version"`
	Role          ShareRole      `json:"role"`
	CommentsState *CommentsState `json:"commentsState,omitempty"`
}

// SharedKind is whether a page shared with this account is an
// organization's page or a personal page's copy.
type SharedKind string

// The kinds of a shared page.
const (
	SharedNode   SharedKind = "node"
	SharedCopyOf SharedKind = "copy"
)
