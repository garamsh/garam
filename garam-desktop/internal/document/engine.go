package document

// Engine holds a document's content as Yjs state, so the edits of the
// page's editor and the hub's own merge by Yjs's rules (ADR-0228).
type Engine interface {
	// Open answers the content state holds, which may be empty.
	Open(state []byte) (Content, error)
}

// Content is one document's Yjs state held open in the engine. It is
// used by one caller at a time.
type Content interface {
	// Apply merges an update an editor made. Bytes Yjs cannot decode
	// are refused.
	Apply(update []byte) error
	// State answers the whole state as one update.
	State() ([]byte, error)
	// StateVector answers the state vector of the state: which edits
	// of each client it holds, in Yjs's encoding.
	StateVector() ([]byte, error)
	// Snapshot answers the state's Yjs snapshot as encoded: its state
	// vector and its delete set, which together tell which units of
	// text it holds.
	Snapshot() ([]byte, error)
	// Text answers the content as text.
	Text() (string, error)
	// Edit applies delta in one step and answers the update it made.
	Edit(delta []Op) ([]byte, error)
	// Close releases the content.
	Close()
}

// Op is one step of a delta over the content: keep Retain units, remove
// Delete units, or put Insert in. A unit is a UTF-16 code unit, as Yjs
// counts.
type Op struct {
	Retain int    `json:"retain,omitempty"`
	Delete int    `json:"delete,omitempty"`
	Insert string `json:"insert,omitempty"`
}
