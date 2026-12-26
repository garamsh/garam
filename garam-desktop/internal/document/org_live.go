package document

// LiveSync is what an organization's page or canvas holds, as one Yjs
// update, and the revision it brings the editor to (ADR-0338).
type LiveSync struct {
	// Update is a Yjs update.
	Update []byte `json:"update"`
	// Revision moves by one with every update the platform keeps.
	Revision int64 `json:"revision"`
}

// LiveCursor is where one screen of a person is in a page (ADR-0428 of
// the platform).
type LiveCursor struct {
	// Connection tells the person's screens apart.
	Connection string `json:"connection"`
	// Person is the person's GRN.
	Person string `json:"person"`
	Name   string `json:"name"`
	// Color is which of six colours is theirs.
	Color int `json:"color"`
	// At is a Yjs relative position in the body; absent once the cursor
	// is gone.
	At []byte `json:"at"`
}
