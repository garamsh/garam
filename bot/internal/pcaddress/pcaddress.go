// Package pcaddress reads the addresses of the PC that this Linux runs in, which the Linux does not have
// itself. On macOS and Windows garam's bots work in a Linux of garam's own (garam ADR-0477): what counts as
// the PC's there is told from outside it, and until it is, nothing may be reached.
package pcaddress

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"time"
)

// Variable names the file the addresses are told in. A PC that runs its bots itself does not set it, and
// its own interfaces are all there is to know.
const Variable = "GARAM_PC_ADDRESSES"

// Holds is how long the addresses last once told: a file that says longer is refused.
const Holds = 30 * time.Second

// ErrNotTold is what nobody told, or told longer ago than it holds.
var ErrNotTold = errors.New("the PC's addresses are not told")

// Told is where the PC's addresses are read. Its zero value is a PC that runs its bots itself: nothing is
// told and nothing is refused.
type Told struct {
	file string
	// uptime is the time since the Linux began, its sleep included: a clock no one sets.
	uptime func() (time.Duration, error)
}

// FromEnvironment is the file the environment names, or the zero Told.
func FromEnvironment() Told {
	return Told{file: os.Getenv(Variable), uptime: uptime}
}

// Set reports whether the PC's addresses are told from outside this Linux.
func (t Told) Set() bool { return t.file != "" }

// written is the file's content.
type written struct {
	// Until is the uptime, in seconds, that Networks hold to.
	Until float64 `json:"until"`
	// Networks are the PC's addresses, each with its network's prefix length.
	Networks *[]netip.Prefix `json:"networks"`
}

// Networks are the PC's addresses as they are told now, each with its network's prefix length. It is
// ErrNotTold where they are missing, cannot be read or hold no more.
func (t Told) Networks() ([]netip.Prefix, error) {
	if !t.Set() {
		return nil, nil
	}
	raw, err := os.ReadFile(t.file)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotTold, err)
	}
	var w written
	if err := json.Unmarshal(raw, &w); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotTold, err)
	}
	if w.Networks == nil {
		return nil, fmt.Errorf("%w: %s names no networks", ErrNotTold, t.file)
	}
	up, err := t.uptime()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotTold, err)
	}
	until := time.Duration(w.Until * float64(time.Second))
	if until <= up || until > up+Holds {
		return nil, fmt.Errorf("%w: they held to %s, and it is %s", ErrNotTold, until, up)
	}

	return *w.Networks, nil
}

// Refuses is nil where addr may be reached as far as the PC goes: it is none of the PC's addresses. It is
// ErrNotTold where that cannot be told.
func (t Told) Refuses(addr netip.Addr) error {
	networks, err := t.Networks()
	if err != nil {
		return err
	}
	if slices.ContainsFunc(networks, func(p netip.Prefix) bool { return p.Addr().Unmap() == addr.Unmap() }) {
		return fmt.Errorf("%s is the PC's own", addr)
	}

	return nil
}
