package document

import "encoding/json"

// Writing is one record of a person's writing on a Cowork page that the
// page's store has not taken, as their PC keeps it (garam ADR-0440).
type Writing struct {
	ID   string `json:"id"`
	Page string `json:"page"`
	// Version is the page's version the writing was made over.
	Version int `json:"version"`
	// Draft is the screens' own, which the core only keeps.
	Draft json.RawMessage `json:"draft"`
}

// WritingPage names a page with unsaved writing and when it last
// changed, in milliseconds since 1970.
type WritingPage struct {
	Page string `json:"page"`
	At   int64  `json:"at"`
}

// Keeping is what became of a record to keep.
type Keeping string

// A record is kept, or is past what may be kept, or nothing is kept
// here.
const (
	Kept    Keeping = "kept"
	KeptNot Keeping = "off"
	Full    Keeping = "full"
)
