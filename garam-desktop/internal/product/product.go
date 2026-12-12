// Package product owns the hub's products: a product with its manager,
// the processes that chain and branch after one another, and the items
// that move along them and split into sub-items (ADR-0219 decisions 14
// and 15).
package product

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// MaxNameRunes is the longest name of a product or a process, in
// characters. An item's title and content follow a document's limits,
// so a bot reads the largest item in one tool answer.
const MaxNameRunes = 200

// Limits of a promotion. The title follows a name's limit; the
// introduction is the size of a document, so a bot reads it whole.
const (
	// MaxSummaryRunes is the longest short intro, in characters.
	MaxSummaryRunes = 300
	// MaxIntroductionBytes is the longest introduction.
	MaxIntroductionBytes = document.MaxContentBytes
	// MaxImageBytes is the largest cover image, as decoded.
	MaxImageBytes = 512 << 10
)

// State is where an item stands.
type State string

// The states of an item.
const (
	// StateOpen is an item at its process, its owner's to act on.
	StateOpen State = "open"
	// StateWaiting is an item waiting on its sub-items.
	StateWaiting State = "waiting"
	// StateDone is an item finished at a final process.
	StateDone State = "done"
)

// Product is a product and its manager: a participant or a group. It
// belongs to the organization it was made in, which it never leaves
// (ADR-0234), and carries the promotion the Store shows once it is
// published.
type Product struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Manager string `json:"manager"`
	// Organization is the joined organization's identifier, as
	// organization.Joined names it. A product kept before products had
	// one and not yet adopted has none and is shown to nobody.
	Organization string    `json:"organization"`
	Promotion    Promotion `json:"promotion"`
	// Published says whether the Store shows the product to those who
	// order. Only a product with a promotion and a process is
	// published.
	Published bool `json:"published"`
}

// Promotion is what the Store shows of a product, written by its
// manager: the card's title and short intro, a longer introduction in
// plain text, and the cover image. Each is empty until it is written.
type Promotion struct {
	Title        string `json:"title"`
	Summary      string `json:"summary"`
	Introduction string `json:"introduction"`
	// Image is a data: URL of a PNG, JPEG, WebP or GIF, never SVG, of
	// at most MaxImageBytes once decoded.
	Image string `json:"image"`
}

// ProductDraft is what an actor gives of a product.
type ProductDraft struct {
	Name    string `json:"name"`
	Manager string `json:"manager"`
}

// Process is a step of a product, owned by a participant or a group.
// Next are the processes after it, of the same product: none makes it
// final, one a chain, several a branch.
type Process struct {
	ID      string   `json:"id"`
	Product string   `json:"product"`
	Name    string   `json:"name"`
	Owner   string   `json:"owner"`
	Next    []string `json:"next"`
}

// ProcessDraft is what an actor gives of a process.
type ProcessDraft struct {
	Name  string   `json:"name"`
	Owner string   `json:"owner"`
	Next  []string `json:"next"`
}

// Item is in one process of its product. A sub-item has its parent, the
// item it was split from; SubItems are its own, in the order they were
// made.
type Item struct {
	ID        string    `json:"id"`
	Product   string    `json:"product"`
	Process   string    `json:"process"`
	Parent    string    `json:"parent"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	State     State     `json:"state"`
	SubItems  []string  `json:"subItems"`
	ChangedAt time.Time `json:"changedAt"`
}

// ItemDraft is what an actor gives of an item. ChangeItem ignores
// Product and Process; CreateItem takes Product from Process where it
// is empty.
type ItemDraft struct {
	// ID is the identifier the item takes, chosen by a caller that must
	// keep a record of the item before it exists; empty chooses one.
	// It is never read from the page or a bot.
	ID      string `json:"-"`
	Product string `json:"product"`
	Process string `json:"process"`
	Title   string `json:"title"`
	Content string `json:"content"`
}

// Move is an item going from a process to the next ones, or, with no
// From, being created in its first. Woken is the wake's outcome, empty
// until the waker answers.
type Move struct {
	ID    string    `json:"id"`
	Item  string    `json:"item"`
	From  string    `json:"from"`
	To    []string  `json:"to"`
	By    string    `json:"by"`
	At    time.Time `json:"at"`
	Woken Woken     `json:"woken"`
}

// Filter picks items. An empty field picks every item. Owner matches a
// process owned by that participant or group, or by a group it leads.
type Filter struct {
	Product string `json:"product"`
	Process string `json:"process"`
	Owner   string `json:"owner"`
	State   State  `json:"state"`
	// Organizations, when set, picks only the items of the products of
	// these organizations. The service sets it to the joined ones, so
	// the page and bots cannot name it.
	Organizations []string `json:"-"`
}

var (
	// ErrName is a product or a process with no name, or one too long.
	ErrName = errorx.NewWithCode(errorx.KindInvalidArgument, "product.name",
		fmt.Sprintf("a product or a process needs a name of at most %d characters", MaxNameRunes), map[string]string{"max": strconv.Itoa(MaxNameRunes)})
	// ErrTitle is an item with no title, or one too long.
	ErrTitle = errorx.NewWithCode(errorx.KindInvalidArgument, "product.title",
		fmt.Sprintf("an item needs a title of at most %d characters", document.MaxTitleRunes), map[string]string{"max": strconv.Itoa(document.MaxTitleRunes)})
	// ErrTooLarge is an item's content over document.MaxContentBytes.
	ErrTooLarge = errorx.NewWithCode(errorx.KindInvalidArgument, "product.too_large",
		fmt.Sprintf("an item's content is at most %d bytes (%d KiB)",
			document.MaxContentBytes, document.MaxContentBytes>>10), map[string]string{"kib": strconv.Itoa(document.MaxContentBytes >> 10)})
	// ErrEncoding is a name, a title or content that is not UTF-8, or
	// that holds a control character but a tab or a line break.
	ErrEncoding = errorx.NewWithCode(errorx.KindInvalidArgument, "product.encoding",
		"a product is text in UTF-8, with no control character but a tab or a line break", nil)
	// ErrManager is a product without a manager, or with one that is no
	// participant and no group.
	ErrManager = errorx.NewWithCode(errorx.KindInvalidArgument, "product.manager", "a product needs a manager: a participant or a group", nil)
	// ErrOwner is a process without an owner, or with one that is no
	// participant and no group.
	ErrOwner = errorx.NewWithCode(errorx.KindInvalidArgument, "product.owner", "a process needs an owner: a participant or a group", nil)
	// ErrActor is an actor that is no participant: a group acts only
	// through its lead.
	ErrActor = errorx.NewWithCode(errorx.KindInvalidArgument, "product.actor", "a product is changed by a participant", nil)
	// ErrNotAllowed is an actor who may not make the change.
	ErrNotAllowed = errorx.NewWithCode(errorx.KindPermissionDenied, "product.not_allowed",
		"only the owner, the product's manager or the process's owner may change it", nil)
	// ErrNext is a next process that is the process itself or no
	// process of its product.
	ErrNext = errorx.NewWithCode(errorx.KindInvalidArgument, "product.next",
		"a process's next processes are other processes of its product", nil)
	// ErrNotNext is a hand-on to no process, or to one that is not next
	// after the item's.
	ErrNotNext = errorx.NewWithCode(errorx.KindInvalidArgument, "product.not_next",
		"an item is handed on to one or more of its process's next processes", nil)
	// ErrNotFinal is finishing an item at a process that has next ones.
	ErrNotFinal = errorx.NewWithCode(errorx.KindFailedPrecondition, "product.not_final",
		"an item is finished only at a final process; hand it on instead", nil)
	// ErrDone is changing or handing on an item that is done.
	ErrDone = errorx.NewWithCode(errorx.KindFailedPrecondition, "product.done", "the item is done and is not changed again", nil)
	// ErrWaiting is handing on or finishing an item that waits on its
	// sub-items.
	ErrWaiting = errorx.NewWithCode(errorx.KindFailedPrecondition, "product.waiting", "the item waits until its sub-items are done", nil)
	// ErrMoved is an item another actor moved between reading it and
	// acting on it.
	ErrMoved = errorx.NewWithCode(errorx.KindAborted, "product.moved", "the item moved meanwhile; read it again", nil)
	// ErrInUse is removing a process that holds an item or that another
	// process names next.
	ErrInUse = errorx.NewWithCode(errorx.KindFailedPrecondition, "product.in_use",
		"a process is removed only while it holds no item and no process names it next", nil)
	// ErrState is a filter's state that is not open, waiting or done.
	ErrState = errorx.NewWithCode(errorx.KindInvalidArgument, "product.state", "an item's state is open, waiting or done", nil)
	// ErrPromotion is a promotion with a title, a short intro or an
	// introduction that is too long or not text.
	ErrPromotion = errorx.NewWithCode(errorx.KindInvalidArgument, "product.promotion",
		fmt.Sprintf("a promotion has a title of at most %d characters, a short intro of at most %d characters "+
			"and an introduction of at most %d KiB", MaxNameRunes, MaxSummaryRunes, MaxIntroductionBytes>>10), map[string]string{"title": strconv.Itoa(MaxNameRunes), "intro": strconv.Itoa(MaxSummaryRunes), "kib": strconv.Itoa(MaxIntroductionBytes >> 10)})
	// ErrImage is a cover image that is no data: URL of a PNG, JPEG,
	// WebP or GIF of at most MaxImageBytes.
	ErrImage = errorx.NewWithCode(errorx.KindInvalidArgument, "product.image",
		fmt.Sprintf("a cover image is a PNG, JPEG, WebP or GIF as a data: URL of at most %d KiB", MaxImageBytes>>10), map[string]string{"kib": strconv.Itoa(MaxImageBytes >> 10)})
	// ErrNotPublishable is publishing a product with no promotion title
	// or short intro, or with no process.
	ErrNotPublishable = errorx.NewWithCode(errorx.KindFailedPrecondition, "product.not_publishable",
		"a product is published with a promotion title, a short intro and at least one process", nil)
	// ErrPublished is removing the last process of a published product.
	ErrPublished = errorx.NewWithCode(errorx.KindFailedPrecondition, "product.published",
		"unpublish the product before removing its last process", nil)
	// ErrNoOrganization is making a product with no organization
	// chosen: products belong to one.
	ErrNoOrganization = errorx.NewWithCode(errorx.KindFailedPrecondition, "product.no_organization",
		"choose an organization to make a product in", nil)
	// ErrUnknownProduct is a product the hub does not hold.
	ErrUnknownProduct = errorx.NewWithCode(errorx.KindNotFound, "product.unknown_product", "no such product", nil)
	// ErrUnknownProcess is a process the hub does not hold, or one of
	// another product than the item's.
	ErrUnknownProcess = errorx.NewWithCode(errorx.KindNotFound, "product.unknown_process", "no such process", nil)
	// ErrUnknownItem is an item the hub does not hold.
	ErrUnknownItem = errorx.NewWithCode(errorx.KindNotFound, "product.unknown_item", "no such item", nil)
)

// name answers s trimmed, or why it is no name.
func name(s string) (string, error) {
	if !text(s) {
		return "", ErrEncoding
	}
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > MaxNameRunes {
		return "", ErrName
	}
	return s, nil
}

// valid answers d with its title trimmed, or why it cannot be kept.
func (d ItemDraft) valid() (ItemDraft, error) {
	if !text(d.Title) || !text(d.Content) {
		return ItemDraft{}, ErrEncoding
	}
	d.Title = strings.TrimSpace(d.Title)
	if d.Title == "" || utf8.RuneCountInString(d.Title) > document.MaxTitleRunes {
		return ItemDraft{}, ErrTitle
	}
	if len(d.Content) > document.MaxContentBytes {
		return ItemDraft{}, ErrTooLarge
	}
	return d, nil
}

// text reports whether s is UTF-8 with no control character but a tab
// or a line break.
func text(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool {
		return r < ' ' && r != '\t' && r != '\n' && r != '\r' || r == 0x7f
	})
}
