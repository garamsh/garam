package space

// Agreed says whether the owner's yes on this PC holds for the space as
// it is. yes is the openedAt garam answered when they gave it, empty
// where they did not, and openedAt the one it answers now, empty while
// the space is closed. Where it does not hold, the PC sends nothing but
// shared pages and asks again: the space was turned off since, and a yes
// is to one opening alone. A new epoch does not say so, since a backup
// brought back draws one too.
func Agreed(yes, openedAt string) bool {
	return openedAt != "" && yes == openedAt
}

// Gone is why garam has no content of an item any more.
type Gone string

// The reasons. An item withdrawn is no longer garam's to keep, and every
// PC that has it keeps its own.
const (
	GoneDeleted   Gone = "deleted"
	GoneWithdrawn Gone = "withdrawn"
)

// Local is an item as a device stands to it. Epoch and Version are those
// of the content last agreed with garam, and zero where none was.
type Local struct {
	Epoch   string `json:"epoch,omitempty"`
	Version int64  `json:"version,omitempty"`
	// Changed says that the device's content is not the agreed one, which
	// it is not either where none was, and Deleted that it was deleted
	// for good here.
	Changed bool `json:"changed,omitempty"`
	Deleted bool `json:"deleted,omitempty"`
}

// Remote is an item as garam answered it. Epoch is the one garam was in
// when the item was last written. garam draws another each time it is
// brought back from a backup, and versions compare within one alone.
type Remote struct {
	Epoch   string `json:"epoch"`
	Version int64  `json:"version"`
	Gone    Gone   `json:"gone,omitempty"`
}

// Step is what a device does with an item.
type Step string

// The steps. Each write names the version of Remote, 0 where garam has
// none, so that one made after it is not written over.
const (
	// StepNone: both have the same.
	StepNone Step = "none"
	// StepSend writes the device's content, and StepDelete that the item
	// is gone.
	StepSend   Step = "send"
	StepDelete Step = "delete"
	// StepTake keeps garam's content in place of the device's.
	StepTake Step = "take"
	// StepMerge merges over the agreed content and StepCompare over
	// nothing, so that whatever differs is asked.
	StepMerge   Step = "merge"
	StepCompare Step = "compare"
	// StepDrop deletes the item here too. StepForget keeps the content
	// and forgets that garam had it.
	StepDrop   Step = "drop"
	StepForget Step = "forget"
)

// Next is the step that brings l and r together. r is nil where garam
// has nothing of the item and no word that it was deleted.
func Next(l Local, r *Remote) Step {
	if r == nil {
		if l.Deleted {
			return StepDrop
		}
		return StepSend
	}
	if r.Gone != "" {
		switch {
		case l.Deleted:
			return StepDrop
		case r.Gone == GoneWithdrawn:
			return StepForget
		case l.Changed:
			// Words written here outlive a deletion elsewhere.
			return StepSend
		}
		return StepDrop
	}
	agreed := l.Version != 0
	same := agreed && l.Epoch == r.Epoch
	switch {
	case same && l.Version == r.Version:
		switch {
		case l.Deleted:
			return StepDelete
		case l.Changed:
			return StepSend
		}
		return StepNone
	case same && l.Version > r.Version:
		// garam went back to before what it agreed to.
		if l.Deleted {
			return StepDelete
		}
		return StepSend
	case l.Deleted:
		// It was written elsewhere since, and stays.
		return StepTake
	case same && l.Changed:
		return StepMerge
	case same, !agreed && !l.Changed:
		return StepTake
	}
	return StepCompare
}
