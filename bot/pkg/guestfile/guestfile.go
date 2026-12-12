// Package guestfile is how a guest helper inside a workspace reads and writes a file for interface 3: a write whole,
// following no symbolic link at any component of its path (FILE-3), and making the directories of
// the path that do not exist (FILE-4); a bounded read follows no link either and stops at the
// caller's bound (READ-1). The Pod and container providers' file helper,
// cmd/workspacefile, and the host sandbox's guest helper, pkg/hostworkspace, both write through it.
package guestfile

import "errors"

// ErrLink is a write or a bounded read whose path passes through a symbolic link (interface 3,
// FILE-3, READ-1).
var ErrLink = errors.New("the path passes through a symbolic link")

// ErrTooLarge is a read of a file longer than the bound the caller gave (interface 3, READ-1).
var ErrTooLarge = errors.New("the file is longer than the bound")

// ErrUnsupported is a write or a read the system cannot make while following no link.
var ErrUnsupported = errors.New("unsupported")
