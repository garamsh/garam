package document

// LiveSync is what an organization's page or canvas holds, as one Yjs
// update, and the revision it brings the editor to (ADR-0338).
type LiveSync struct {
	// Update is a Yjs update.
	Update []byte `json:"update"`
	// Revision moves by one with every update the platform keeps.
	Revision int64 `json:"revision"`
}
