// Package material records the organization of each mail, chat message
// and document a bot handles, so that a bot's notice of several
// organizations' material counts them (ADR-0262). It records and
// refuses nothing.
package material

import "time"

// Kind is what a handled item is.
type Kind string

// The kinds of item a bot handles.
const (
	KindMail     Kind = "mail"
	KindChat     Kind = "chat"
	KindDocument Kind = "document"
)

// Record is one item a bot handled and the organization it belongs to.
type Record struct {
	Bot          string
	Kind         Kind
	Item         string
	Organization string
	At           time.Time
}

// Tag is the organization one item of a kind belongs to. An item that
// bots of two organizations handled has a tag for each.
type Tag struct {
	Item         string `json:"item"`
	Organization string `json:"organization"`
}
