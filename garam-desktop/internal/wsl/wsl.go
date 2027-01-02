// Package wsl holds garam's Linux on Windows, a WSL 2 distribution of
// garam's own (ADR-0477): it makes the distribution from the signed system,
// with a mark that says garam made it, and removes none that lacks it.
package wsl

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf16"
)

// Runner runs wsl.exe with args, giving it stdin, and answers what it
// wrote.
type Runner interface {
	Run(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error)
}

// Error is a run of wsl.exe that failed.
type Error struct {
	// Args is what it was run with.
	Args []string
	// Said is what it wrote, which is WSL's own message.
	Said string
	Err  error
}

func (e *Error) Error() string {
	return fmt.Sprintf("wsl %s: %v: %s", strings.Join(e.Args, " "), e.Err, e.Said)
}

// Unwrap is how the run ended.
func (e *Error) Unwrap() error { return e.Err }

// noDistributions is what wsl.exe says where the account has none, in every
// language.
const noDistributions = "WSL_E_DEFAULT_DISTRO_NOT_FOUND"

// How long a run of wsl.exe that has work to do is waited for: a WSL
// that hangs would leave the holder waiting without a word. They are
// variables for the tests.
var (
	listLimit = time.Minute
	// readLimit covers the start of WSL's virtual machine.
	readLimit     = 3 * time.Minute
	importLimit   = 30 * time.Minute
	programsLimit = 10 * time.Minute
)

// registered is the names of the account's distributions.
func registered(ctx context.Context, run Runner) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, listLimit)
	defer cancel()
	out, err := run.Run(ctx, nil, "--list", "--quiet")
	if err != nil {
		var failed *Error
		if errors.As(err, &failed) && strings.Contains(failed.Said, noDistributions) {
			return nil, nil
		}
		return nil, fmt.Errorf("list the distributions: %w", err)
	}
	return strings.Fields(string(out)), nil
}

// text is what wsl.exe wrote, which a WSL that does not heed WSL_UTF8
// writes in UTF-16.
func text(b []byte) string {
	if len(b) < 2 || len(b)%2 != 0 || (b[1] != 0 && !(b[0] == 0xff && b[1] == 0xfe)) {
		return string(b)
	}
	units := make([]uint16, len(b)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return strings.TrimPrefix(string(utf16.Decode(units)), "\ufeff")
}
