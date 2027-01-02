package screen

import (
	"context"
	"time"
)

// Tab is one page of a browser target.
type Tab struct {
	ID    string `json:"id"`
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
}

// Bounds is the box of an element, in the page's CSS pixels from its top left.
type Bounds struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Element is one element of a screen_read answer: a WAI-ARIA role, the accessible name, the value
// where it has one that may be told, its box and its depth in the tree. Ref is what a later call names
// it by, valid for that answer alone.
type Element struct {
	Ref    string `json:"ref"`
	Role   string `json:"role"`
	Name   string `json:"name,omitempty"`
	Value  string `json:"value,omitempty"`
	Bounds Bounds `json:"bounds"`
	Depth  int    `json:"depth"`
}

// Node is an element as a target reads it, with the handle the target acts on it by, which the engine
// never sees.
type Node struct {
	Element
	Handle int64 `json:"-"`
}

// Reading is what a target reads of a tab: its elements in document order, at most MaxElements, and
// the host of the page they are of.
type Reading struct {
	Host      string
	Nodes     []Node
	Truncated bool
}

// MaxElements is the most elements one screen_read answers (bot ADR 0106 decision 6).
const MaxElements = 500

// Target is one screen the daemon works on a Bot's behalf. The server above it holds the refs and the
// permission; a Target holds the endpoint.
type Target interface {
	// Tabs lists the open pages.
	Tabs(ctx context.Context) ([]Tab, error)
	// Open opens a page at url, which CheckURL has passed, in a tab of its own.
	Open(ctx context.Context, url string) (Tab, error)
	// Navigate takes a tab to url.
	Navigate(ctx context.Context, tab, url string) error
	// Read lists the elements of a tab.
	Read(ctx context.Context, tab string) (Reading, error)
	// Screenshot is the tab as a PNG.
	Screenshot(ctx context.Context, tab string) ([]byte, error)
	// Click presses the element of handle.
	Click(ctx context.Context, tab string, handle int64) error
	// ClickAt presses the point and answers the handle of the element there, zero where none is.
	ClickAt(ctx context.Context, tab string, x, y float64) (int64, error)
	// Type puts text in the element of handle.
	Type(ctx context.Context, tab string, handle int64, text string) error
	// Insert puts text where the page has its focus, as a person typing does.
	Insert(ctx context.Context, tab, text string) error
	// Scroll moves the tab by dx and dy pixels.
	Scroll(ctx context.Context, tab string, dx, dy float64) error
	// Close ends the target and all it holds.
	Close() error
}

// Handed is a Target that is told while a person holds it.
type Handed interface {
	// HandedTo says that the person holds the target until until, unless they renew it, and with a zero until
	// that they hold it no more.
	HandedTo(until time.Time) error
}

// Showing is a Target that holds what its pages show to what the Bot's task may be shown.
type Showing interface {
	// Drawn are the hosts of the documents tab shows now: its own and those of the frames in it. An address it
	// is on the way to is not one of them. It fails for a tab it does not find.
	Drawn(ctx context.Context, tab string) ([]string, error)
	// Shows is asked before the Bot is answered what a page of host shows, and fails where it is not to be.
	Shows(host string) error
}
