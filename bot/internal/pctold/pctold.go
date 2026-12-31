// Package pctold reads what the PC around a Linux of garam's own tells it (garam ADR-0477): files that each
// hold for a moment alone, so that once nobody tells it any more, it is not taken for what is so.
//
// Each file is a JSON object, replaced whole by a rename, of at most 64 KiB:
//
//	{"until": 1234.5, "wall": 1767225600.5, ...}
//
// The file and its folder belong to root or to the reader's own account, and no other may write either.
//
// "until" is the uptime of the Linux in seconds, its sleep included (CLOCK_BOOTTIME), that the rest holds to,
// at most 30 seconds from now. "wall" is what the wall clock of the Linux says at that moment: where the two
// clocks no longer agree, the Linux stood still or its clock was set, and the file holds no more. A reader
// ignores a member it does not know. A member that changes its meaning takes a new name, which closes an older
// reader: it refuses a file that lacks one it knows.
package pctold

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"time"
)

// Holds is how long what is told lasts: a file that says longer is refused.
const Holds = 30 * time.Second

// apart is how far a file's two clocks may be from each other.
const apart = time.Second

// maxFile bounds a file.
const maxFile = 64 << 10

// Err is what nobody told, or told longer ago than it holds.
var Err = errors.New("the PC does not tell it")

// File is where one thing is told. Its zero value is a PC that runs its bots itself, which tells nothing.
type File struct {
	set  bool
	path string
}

// Named is the file that the environment's variable names, or the zero File where it is not set. A variable
// set to nothing names no file that can be read.
func Named(variable string) File {
	path, set := os.LookupEnv(variable)

	return File{set: set, path: path}
}

// Required is f for a process that another told that f is to be followed: where its own environment names no
// file, f cannot be read.
func (f File) Required() File {
	f.set = true

	return f
}

// Set reports whether it is told from outside this Linux.
func (f File) Set() bool { return f.set }

// Read reads the file's JSON into v. It answers Err where the file is missing, cannot be read or holds no more.
func (f File) Read(v any) error {
	raw, err := f.content()
	if err != nil {
		return fmt.Errorf("%w: %w", Err, err)
	}
	var said struct {
		Until float64 `json:"until"`
		Wall  float64 `json:"wall"`
	}
	if err := errors.Join(json.Unmarshal(raw, &said), json.Unmarshal(raw, v)); err != nil {
		return fmt.Errorf("%w: %w", Err, err)
	}
	if err := holds(said.Until, said.Wall); err != nil {
		return fmt.Errorf("%w: %w", Err, err)
	}

	return nil
}

func (f File) content() ([]byte, error) {
	folder, err := os.Stat(filepath.Dir(f.path))
	if err != nil {
		return nil, err
	}
	if err := ours(folder); err != nil {
		return nil, err
	}
	file, err := os.Open(f.path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if err := ours(info); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxFile+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxFile {
		return nil, fmt.Errorf("%s is larger than %d bytes", f.path, maxFile)
	}

	return raw, nil
}

// ours is why another account than root and this process's own could have written what info is of, a file or its
// folder.
func ours(info fs.FileInfo) error {
	if by, ok := owner(info); !ok || by != 0 && by != os.Geteuid() {
		return fmt.Errorf("%s belongs to an account that is neither root nor this one", info.Name())
	}
	if info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("others than its owner may write %s", info.Name())
	}

	return nil
}

// holds is why what a file says to the uptime until, when the wall clock says wall, holds no more.
func holds(until, wall float64) error {
	up, err := uptime()
	if err != nil {
		return err
	}
	left := until - up.Seconds()
	if left <= 0 || left > Holds.Seconds() {
		return fmt.Errorf("it held to %.1f s, and it is %.1f s", until, up.Seconds())
	}
	now := float64(time.Now().UnixNano()) / float64(time.Second)
	if math.Abs(wall-now-left) > apart.Seconds() {
		return errors.New("the Linux stood still, or its clock was set, since it was told")
	}

	return nil
}
