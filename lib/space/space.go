// Package space holds the rules by which a person's devices keep their
// own documents, tasks and skills in step through garam (ADR-0522): what an item
// is (space.go, content.go), what a device does with one (step.go), how
// two changes of one become one (merge.go, body.go, canvas.go, tasks.go),
// where a page stands (tree.go) and which PC's bot works (who.go).
//
// garam keeps items and decides none of this. A device that is not
// written in Go follows the same rules by the files of vectors/, which
// the tests here read too.
package space

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
)

// Format is the form of content this release writes. A device writes
// nothing over an item whose content has a higher one.
const Format = 1

// Kind is what an item is.
type Kind string

// The kinds of item. A comment is an item of its own, under the page or
// the task it is on, so that two written at once never meet.
const (
	KindPage    Kind = "page"
	KindTask    Kind = "task"
	KindComment Kind = "comment"
	KindSkill   Kind = "skill"
)

// The limits of an item and of one person's space. A deployment sets the
// bytes of the files lower or higher.
const (
	MaxContentBytes = 2 << 20
	MaxItems        = 50_000
	MaxTextBytes    = 200 << 20
	MaxFileBytes    = 100 << 20
	MaxFilesBytes   = 2 << 30
	// MaxWrites and MaxWritesBytes bound one request of writes.
	MaxWrites      = 100
	MaxWritesBytes = 4 << 20
)

// Held is one item as a device has it agreed with garam.
type Held struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
	// File is the ID of the item's file, kept whole on this device, and
	// empty where the item has none.
	File string `json:"file,omitempty"`
}

// Whole is the digest of everything a device holds. A device turns the
// space off by it: garam deletes its own only where what garam keeps has
// the same one, which says that the device has the last version of every
// item and every file (ADR-0522 decision 15). IDs hold no space and no
// line break.
func Whole(held []Held) string {
	lines := make([]string, 0, len(held))
	for _, h := range held {
		lines = append(lines, fmt.Sprintf("%s %d %s\n", h.ID, h.Version, h.File))
	}
	slices.Sort(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "")))
	return hex.EncodeToString(sum[:])
}
