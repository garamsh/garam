// Package pcaddress reads the addresses of the PC that this Linux runs in, which the Linux does not have
// itself. On macOS and Windows garam's bots work in a Linux of garam's own (garam ADR-0477): what counts as
// the PC's there is told from outside it, and until it is, nothing may be reached.
//
// The file has the form of pctold with one member of its own, and garam's egress gateway reads it too:
//
//	{"until": 1234.5, "wall": 1767225600.5, "networks": ["192.168.0.4/24", "2001:db8::5/64"]}
//
// "networks" are the PC's addresses, each with its network's prefix length and without a
// zone, in whose place the whole file is refused. An IPv4 address is written as one, not mapped into IPv6. An empty list says that the PC has no address, so
// whoever cannot tell writes no file.
package pcaddress

import (
	"cmp"
	"errors"
	"fmt"
	"net/netip"
	"slices"

	"github.com/garamsh/garam/bot/internal/pctold"
)

// Variable names the file the addresses are told in. A PC that runs its bots itself does not set it, and
// its own interfaces are all there is to know. Set to nothing, it names no file that can be read.
const Variable = "GARAM_PC_ADDRESSES"

// ErrNotTold is what nobody told, or told longer ago than it holds.
var ErrNotTold = errors.New("the PC's addresses are not told")

// Told is where the PC's addresses are read. Its zero value is a PC that runs its bots itself: nothing is
// told and nothing is refused.
type Told struct{ file pctold.File }

// FromEnvironment is the file the environment names, or the zero Told.
func FromEnvironment() Told { return Told{file: pctold.Named(Variable)} }

// Required is t for a process that another told that the PC's addresses are to be followed: where its own
// environment names no file, it is told nothing and refuses everything.
func (t Told) Required() Told { return Told{file: t.file.Required()} }

// Set reports whether the PC's addresses are told from outside this Linux.
func (t Told) Set() bool { return t.file.Set() }

// Networks are the PC's addresses as they are told now, in order, each with its network's prefix length. It is
// ErrNotTold where they are missing, cannot be read or hold no more.
func (t Told) Networks() ([]netip.Prefix, error) {
	if !t.Set() {
		return nil, nil
	}
	networks, err := read(t.file)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotTold, err)
	}

	return networks, nil
}

func read(file pctold.File) ([]netip.Prefix, error) {
	var w struct {
		Networks *[]string `json:"networks"`
	}
	if err := file.Read(&w); err != nil {
		return nil, err
	}
	if w.Networks == nil {
		return nil, errors.New("it names no networks")
	}
	networks := make([]netip.Prefix, 0, len(*w.Networks))
	for _, said := range *w.Networks {
		network, err := netip.ParsePrefix(said)
		if err != nil {
			return nil, err
		}
		if network.Addr().Is4In6() {
			return nil, fmt.Errorf("%s is an IPv4 address written as an IPv6 one", said)
		}
		networks = append(networks, network)
	}
	slices.SortFunc(networks, func(a, b netip.Prefix) int {
		return cmp.Or(a.Addr().Compare(b.Addr()), a.Bits()-b.Bits())
	})

	return networks, nil
}

// Refuses is nil where addr may be reached as far as the PC goes: it is none of the PC's addresses and
// in none of their networks. It is ErrNotTold where that cannot be told.
func (t Told) Refuses(addr netip.Addr) error {
	networks, err := t.Networks()
	if err != nil {
		return err
	}
	if LeadsInto(networks, addr) {
		return fmt.Errorf("%s is the PC's own or in a network of the PC's", addr)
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
	leads := leadsTo(addr)

	return slices.ContainsFunc(networks, func(p netip.Prefix) bool { return slices.Contains(leads, p.Addr().WithZone("").Unmap()) })
}

// LeadsInto reports whether addr leads, as LeadsTo has it, to the address of one of networks or to another of
// its network. A prefix length that no network has, below 8 in IPv4 or 16 in IPv6, stands for the address
// alone: it would take in every address there is.
func LeadsInto(networks []netip.Prefix, addr netip.Addr) bool {
	leads := leadsTo(addr)

	return LeadsTo(networks, addr) || slices.ContainsFunc(networks, func(p netip.Prefix) bool {
		return !TooWide(p) && slices.ContainsFunc(leads, p.Contains)
	})
}

// TooWide reports whether no network has the prefix length of p, so that LeadsInto takes it for its address alone.
func TooWide(p netip.Prefix) bool {
	widest := 8
	if p.Addr().Is6() {
		widest = 16
	}

	return p.Bits() < widest
}

// leadsTo are the addresses that addr leads to: itself, and the IPv4 address it carries.
func leadsTo(addr netip.Addr) []netip.Addr {
	addr = addr.WithZone("").Unmap()
	leads := []netip.Addr{addr}
	if b := addr.As16(); nat64.Contains(addr) {
		leads = append(leads, netip.AddrFrom4([4]byte(b[12:])))
	} else if sixToFour.Contains(addr) {
		leads = append(leads, netip.AddrFrom4([4]byte(b[2:6])))
	}

	return leads
}
