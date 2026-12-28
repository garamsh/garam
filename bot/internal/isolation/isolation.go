// Package isolation keeps which Bots of a PC their owner turned isolation off for (garam ADR-0451).
//
// The choice is one file for one Bot, <Dir>/<user ID>/<Bot's identity>, in a folder only root writes.
// The daemon only reads it; "garam-bot isolation-off" and "isolation-on", run as root, write it.
package isolation

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/google/uuid"
)

// Dir is the folder of the entries, which no workspace is shown.
const Dir = "/var/lib/garam/isolation"

// version is the version of an entry's format this package knows.
const version = 1

// maxEntry bounds what is read of an entry.
const maxEntry = 4 << 10

// entry is what an entry holds: {"version":1,"isolation":"off"}.
type entry struct {
	Version   int    `json:"version"`
	Isolation string `json:"isolation"`
}

// Entries are the entries of one person's account.
type Entries struct {
	// top is the folder from which each folder down to an entry is checked, and owner the uid that
	// alone may own and write them.
	top, dir string
	owner    uint32
	user     int
}

// New are the entries of the account user below Dir, taken only where they and each folder above
// them are root's.
func New(user int) Entries { return Entries{top: "/", dir: Dir, owner: 0, user: user} }

// Off reports whether the entry of the Bot of identity turns its isolation off. Anything that cannot
// be read, is not root's alone, or is of a version or a form this package does not know, is false: the
// Bot is isolated.
func (e Entries) Off(identity string) bool {
	if id, err := uuid.Parse(identity); err != nil || id.String() != identity {
		return false
	}
	path := filepath.Join(e.dir, strconv.Itoa(e.user), identity)
	rest, err := filepath.Rel(e.top, path)
	if err != nil {
		return false
	}
	at := e.top
	parts := strings.Split(rest, string(filepath.Separator))
	if !e.rootsAlone(at, fs.ModeDir) {
		return false
	}
	for i, part := range parts {
		at = filepath.Join(at, part)
		kind := fs.ModeDir
		if i == len(parts)-1 {
			kind = 0
		}
		if !e.rootsAlone(at, kind) {
			return false
		}
	}

	return turnsOff(path)
}

// rootsAlone reports whether path is of kind, no link, the owner's, and writable by no one else.
func (e Entries) rootsAlone(path string, kind fs.FileMode) bool {
	info, err := os.Lstat(path)
	if err != nil || info.Mode().Type() != kind || info.Mode().Perm()&0o022 != 0 {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)

	return ok && stat.Uid == e.owner
}

func turnsOff(path string) bool {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0) //nolint:gosec // G304: the entry's own path, checked above
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxEntry+1))
	if err != nil || len(data) > maxEntry {
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var held entry
	if decoder.Decode(&held) != nil || decoder.Decode(new(any)) != io.EOF {
		return false
	}

	return held.Version == version && held.Isolation == "off"
}
