// Package pcaddress reads the addresses of the PC that this Linux runs in, which the Linux does not have
// itself. On macOS and Windows garam's bots work in a Linux of garam's own (garam ADR-0477): what counts as
// the PC's there is told from outside it, and until it is, nothing may be reached.
//
// The file is garam's egress gateway's too, so what follows is a form two repositories read. It is a JSON
// object, replaced whole by a rename, of at most 64 KiB:
//
//	{"until": 1234.5, "wall": 1767225600.5, "networks": ["192.168.0.4/24", "2001:db8::5/64"]}
//
// "until" is the uptime of the Linux in seconds, its sleep included (CLOCK_BOOTTIME), that the rest holds to,
// at most 30 seconds from now. "wall" is what the wall clock of the Linux says at that moment: where the two
// clocks no longer agree, the Linux stood still or its clock was set, and the file holds no more. "networks"
// are the PC's addresses, each with its network's prefix length and, where it had a zone, without it. An empty
// list says that the PC has no address, so whoever cannot tell writes no file. A reader ignores a member it
// does not know. A member that changes its meaning takes a new name, which closes an older reader: it refuses
// a file that lacks one it knows.
package pcaddress

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/netip"
	"os"
	"slices"
	"strings"
	"time"
)

// Variable names the file the addresses are told in. A PC that runs its bots itself does not set it, and
// its own interfaces are all there is to know. Set to nothing, it names no file that can be read.
const Variable = "GARAM_PC_ADDRESSES"

// Holds is how long the addresses last once told: a file that says longer is refused.
const Holds = 30 * time.Second

// apart is how far the file's two clocks may be from each other.
const apart = time.Second

// maxFile bounds the file.
const maxFile = 64 << 10

// ErrNotTold is what nobody told, or told longer ago than it holds.
var ErrNotTold = errors.New("the PC's addresses are not told")

// Told is where the PC's addresses are read. Its zero value is a PC that runs its bots itself: nothing is
// told and nothing is refused.
type Told struct {
	set  bool
	file string
}

// FromEnvironment is the file the environment names, or the zero Told.
func FromEnvironment() Told {
	file, set := os.LookupEnv(Variable)

	return Told{set: set, file: file}
}

// Required is t for a process that another told that the PC's addresses are to be followed: where its own
// environment names no file, it is told nothing and refuses everything.
func (t Told) Required() Told {
	t.set = true

	return t
}

// Set reports whether the PC's addresses are told from outside this Linux.
func (t Told) Set() bool { return t.set }

// Networks are the PC's addresses as they are told now, in order, each with its network's prefix length. It is
// ErrNotTold where they are missing, cannot be read or hold no more.
func (t Told) Networks() ([]netip.Prefix, error) {
	if !t.set {
		return nil, nil
	}
	networks, err := read(t.file)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotTold, err)
	}

	return networks, nil
}

func read(file string) ([]netip.Prefix, error) {
	f, err := os.Open(file) //nolint:gosec // the unit's environment names it
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxFile {
		return nil, fmt.Errorf("%s is larger than %d bytes", file, maxFile)
	}
	var w struct {
		Until    float64   `json:"until"`
		Wall     float64   `json:"wall"`
		Networks *[]string `json:"networks"`
	}
	if err := json.Unmarshal(raw, &w); err != nil {
		return nil, err
	}
	if w.Networks == nil {
		return nil, fmt.Errorf("%s names no networks", file)
	}
	if err := holds(w.Until, w.Wall); err != nil {
		return nil, err
	}
	networks := make([]netip.Prefix, 0, len(*w.Networks))
	for _, said := range *w.Networks {
		addr, bits, _ := strings.Cut(said, "/")
		addr, _, _ = strings.Cut(addr, "%")
		network, err := netip.ParsePrefix(addr + "/" + bits)
		if err != nil {
			return nil, err
		}
		networks = append(networks, network)
	}
	slices.SortFunc(networks, func(a, b netip.Prefix) int {
		return cmp.Or(a.Addr().Compare(b.Addr()), a.Bits()-b.Bits())
	})

	return networks, nil
}

// holds is why what a file says to the uptime until, when the wall clock says wall, holds no more.
func holds(until, wall float64) error {
	up, err := uptime()
	if err != nil {
		return err
	}
	left := until - up.Seconds()
	if left <= 0 || left > Holds.Seconds() {
		return fmt.Errorf("they held to %.1f s, and it is %.1f s", until, up.Seconds())
	}
	now := float64(time.Now().UnixNano()) / float64(time.Second)
	if math.Abs(wall-now-left) > apart.Seconds() {
		return errors.New("the Linux stood still, or its clock was set, since they were told")
	}

	return nil
}

// Refuses is nil where addr may be reached as far as the PC goes: it is none of the PC's addresses. It is
// ErrNotTold where that cannot be told.
func (t Told) Refuses(addr netip.Addr) error {
	networks, err := t.Networks()
	if err != nil {
		return err
	}
	if LeadsTo(networks, addr) {
		return fmt.Errorf("%s is the PC's own", addr)
	}

	return nil
}

// nat64 and sixToFour are the prefixes whose addresses lead to the IPv4 address they carry.
var (
	nat64     = netip.MustParsePrefix("64:ff9b::/96")
	sixToFour = netip.MustParsePrefix("2002::/16")
)

// LeadsTo reports whether addr leads to the address of one of networks: it is that address, whatever its zone,
// or carries it, mapped into IPv6 or for a NAT64 or 6to4 gateway.
func LeadsTo(networks []netip.Prefix, addr netip.Addr) bool {
	addr = addr.WithZone("").Unmap()
	leads := []netip.Addr{addr}
	if b := addr.As16(); nat64.Contains(addr) {
		leads = append(leads, netip.AddrFrom4([4]byte(b[12:])))
	} else if sixToFour.Contains(addr) {
		leads = append(leads, netip.AddrFrom4([4]byte(b[2:6])))
	}

	return slices.ContainsFunc(networks, func(p netip.Prefix) bool { return slices.Contains(leads, p.Addr().WithZone("").Unmap()) })
}
