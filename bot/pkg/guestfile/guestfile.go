// Package guestfile is how a guest helper inside a workspace writes a file for interface 3: whole,
// following no symbolic link at any component of its path (FILE-3), and making the directories of
// the path that do not exist (FILE-4). The Pod and container providers' file helper,
// cmd/workspacefile, and the host sandbox's guest helper, pkg/hostworkspace, both write through it.
package guestfile

import "errors"

// ErrLink is a write whose path passes through a symbolic link (interface 3, FILE-3).
var ErrLink = errors.New("the path passes through a symbolic link")

// ErrUnsupported is a write the system cannot make while following no link.
var ErrUnsupported = errors.New("unsupported")
