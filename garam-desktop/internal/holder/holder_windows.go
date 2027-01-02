package holder

// WithoutLoginsDisk is for the Linux of a Windows PC, which is one
// disk: its logins lie there, with no disk of their own to open
// (ADR-0477 decision 42). No other system's build has it.
func (h *Holder) WithoutLoginsDisk() { h.keyless = true }
