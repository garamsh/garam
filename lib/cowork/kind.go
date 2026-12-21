package cowork

import (
	"crypto/rand"
	"encoding/base32"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Kind is what a property holds. The list is closed and grows by an
// ADR: a new kind is one entry in [kinds] and its parse, its
// operators and, where it orders, its comparison.
type Kind string

// The kinds a property may be.
const (
	// KindText is a line of text.
	KindText Kind = "text"
	// KindNumber is a finite number.
	KindNumber Kind = "number"
	// KindCheckbox is true or false; a page without one reads false.
	KindCheckbox Kind = "checkbox"
	// KindDate is a day or a time, and an optional end.
	KindDate Kind = "date"
	// KindPerson is one member or bot.
	KindPerson Kind = "person"
	// KindPeople is several members or bots, each once.
	KindPeople Kind = "people"
	// KindStatus is one of [Statuses], in their order.
	KindStatus Kind = "status"
	// KindSelect is one of the definition's options, in their order.
	KindSelect Kind = "select"
	// KindRelation is the ID of another page. Only the built-in room is
	// one in the first build, so a sheet does not define it.
	KindRelation Kind = "relation"
)

// Kinds are the kinds a sheet may define, in the order a client
// offers them.
var Kinds = []Kind{KindStatus, KindPerson, KindPeople, KindDate, KindSelect, KindText, KindNumber, KindCheckbox}

// Status is the value of a status property.
type Status string

// The statuses, in their order. Waiting waits on something outside,
// and review on a person: a bot's item set to review tells its owner
// (ADR-0363 decision 10).
const (
	StatusPlanned Status = "planned"
	StatusDoing   Status = "doing"
	StatusWaiting Status = "waiting"
	StatusReview  Status = "review"
	StatusDone    Status = "done"
)

// Statuses are the values a status takes, in order.
var Statuses = []Status{StatusPlanned, StatusDoing, StatusWaiting, StatusReview, StatusDone}

// Color is the colour of a select option.
type Color string

// The colours an option may have.
const (
	ColorGray   Color = "gray"
	ColorBrown  Color = "brown"
	ColorOrange Color = "orange"
	ColorYellow Color = "yellow"
	ColorGreen  Color = "green"
	ColorBlue   Color = "blue"
	ColorPurple Color = "purple"
	ColorPink   Color = "pink"
	ColorRed    Color = "red"
)

// Colors are the colours an option may have.
var Colors = []Color{ColorGray, ColorBrown, ColorOrange, ColorYellow, ColorGreen, ColorBlue, ColorPurple, ColorPink, ColorRed}

// PropertyID names a property. A built-in property's ID is its name;
// a defined one's never changes, so a rename rewrites no value.
type PropertyID string

// Option is one value a select property takes.
type Option struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color Color  `json:"color"`
}

// Definition is one property a page's children have.
type Definition struct {
	ID   PropertyID `json:"id"`
	Name string     `json:"name"`
	Kind Kind       `json:"kind"`
	// Options are a select's values, in the order it sorts and groups
	// them; only a select has them.
	Options []Option `json:"options,omitempty"`
	// Day makes a date a day or a range of days, never a time.
	Day bool `json:"day,omitempty"`
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

var idEncoding = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

// NewID makes the ID of a property or an option: ten random letters
// and digits, which no built-in property's name is.
func NewID() string {
	b := make([]byte, 7)
	_, _ = rand.Read(b)
	return idEncoding.EncodeToString(b)[:10]
}

// check refuses a definition a sheet may not hold.
func (d Definition) check() error {
	_, builtin := builtinByID[d.ID]
	if builtin || !idPattern.MatchString(string(d.ID)) || !name(d.Name) || !slices.Contains(Kinds, d.Kind) {
		return ErrSheet
	}
	if d.Day && d.Kind != KindDate {
		return ErrSheet
	}
	if d.Kind != KindSelect {
		if len(d.Options) > 0 {
			return ErrSheet
		}
		return nil
	}
	if len(d.Options) == 0 || len(d.Options) > MaxOptions {
		return ErrSheet
	}
	seen := map[string]bool{}
	for _, o := range d.Options {
		if seen[o.ID] || !idPattern.MatchString(o.ID) || !name(o.Name) || !slices.Contains(Colors, o.Color) {
			return ErrSheet
		}
		seen[o.ID] = true
	}
	return nil
}

func (d Definition) option(id string) int {
	return slices.IndexFunc(d.Options, func(o Option) bool { return o.ID == id })
}

// name says whether s is a name: 1 to MaxNameRunes characters of text
// on one line, not only spaces.
func name(s string) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= MaxNameRunes && line(s)
}

// text says whether s is text a person may keep: valid UTF-8 with no
// control character but a tab or a line break.
func text(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool {
		return r < ' ' && r != '\t' && r != '\n' && r != '\r' || r == 0x7f
	})
}

// line is text on one line.
func line(s string) bool {
	return text(s) && !strings.ContainsAny(s, "\r\n")
}
