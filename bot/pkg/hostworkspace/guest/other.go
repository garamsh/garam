//go:build !linux

package guest

import (
	"errors"
	"fmt"
	"io"
)

var errLinuxOnly = errors.New("the host sandbox runs on Linux alone")

func unreadable() error { return nil }

func network([]string) error { return errLinuxOnly }

func serve([]string) error { return errLinuxOnly }

func run([]string) error { return errLinuxOnly }

func folders(string, io.Reader, io.Writer) error { return errLinuxOnly }

// Moved is Shell's child on Linux; elsewhere it runs none.
func Moved(args []string, stderr io.Writer) int { return Shell(args, stderr) }

// Shell is what a sandbox on Linux puts before a command; elsewhere it
// runs none.
func Shell(_ []string, stderr io.Writer) int {
	fmt.Fprintln(stderr, errLinuxOnly)

	return 1
}
