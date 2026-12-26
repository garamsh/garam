package versions

// Report is what `garam-launch state` prints: what the launcher goes by
// that the app needs as it looks for a version.
type Report struct {
	// Allowed is false where the administrator turned updates in the app
	// off.
	Allowed bool `json:"allowed"`
	// Folder is where the person's versions lie, each in a folder of its
	// name.
	Folder string `json:"folder"`
	// Package is the package's version, and SystemPart the number of the
	// system part it installed.
	Package    string     `json:"package"`
	SystemPart int        `json:"systemPart"`
	App        PartReport `json:"app"`
	Daemon     PartReport `json:"daemon"`
}

// PartReport is what the launcher says of the app or the daemon.
type PartReport struct {
	// On was turned on last, and Highest is the highest that ran.
	On      string `json:"on"`
	Highest string `json:"highest"`
	// Current ran last, "" where no launcher started the part yet, and
	// Next is what its next start runs.
	Current string `json:"current"`
	Next    string `json:"next"`
	// Refused were undone, and are not started or offered again.
	Refused []string `json:"refused"`
	// Undone is the one of them that would run in place of what ran last,
	// or "": the part went back from it.
	Undone string `json:"undone"`
}

// Offers says whether the launcher would take version for the part.
func (p PartReport) Offers(version string) bool {
	for _, r := range p.Refused {
		if r == version {
			return false
		}
	}
	return p.Highest == "" || Compare(version, p.Highest) >= 0
}
