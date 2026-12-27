//go:build !linux

package guest

import (
	"errors"
	"io"
)

var errLinuxOnly = errors.New("the host sandbox runs on Linux alone")

func unreadable() error { return nil }

func network([]string) error { return errLinuxOnly }

func serve([]string) error { return errLinuxOnly }

func run([]string) error { return errLinuxOnly }

func folders(string, io.Reader, io.Writer) error { return errLinuxOnly }

// Named is what the program does by one of the names a sandbox on Linux
// runs it by; elsewhere it has none.
func Named(string, []string, io.Writer) (int, bool) { return 0, false }
