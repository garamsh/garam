package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"time"
)

// What the PC tells of itself holds for a moment alone, so that a PC
// that sleeps or ended is not taken for the one it was. The files are
// read by the bots' daemon and proxies and by the gateway, and
// bot/internal/pctold states their form. The Linux says how long each
// holds, by its own clocks and from before it asked the PC: whatever
// time the answer takes is taken off.

// holds is how long what is told lasts, the longest its readers take.
const holds = 30 * time.Second

// Memory is the PC's memory in bytes: all of it, and what it can still
// give out.
type Memory struct {
	Total     uint64 `json:"total"`
	Available uint64 `json:"available"`
}

type addresses struct {
	// Networks are the PC's addresses, each with its network's prefix
	// length.
	Networks []string `json:"networks"`
}

// until is to when a file holds, by both clocks of the Linux.
type until struct {
	Until float64 `json:"until"`
	Wall  float64 `json:"wall"`
}

// clocks are two clocks of the Linux at one moment. Where they no longer
// agree, the Linux stood still between.
type clocks struct {
	// up is the uptime, sleep included, and wall the time since 1970.
	up, wall time.Duration
}

// stamp is content as what the PC told of name since c.
func (c clocks) stamp(name string, content []byte) ([]byte, error) {
	to := until{(c.up + holds).Seconds(), (c.wall + holds).Seconds()}
	var stamped []byte
	var err error
	if name == PCMemory {
		var m Memory
		if err = strictly(content, &m); err == nil && (m.Total == 0 || m.Available > m.Total) {
			err = errors.New("it is no memory")
		}
		stamped, _ = json.Marshal(struct {
			until
			Memory
		}{to, m})
	} else {
		var a addresses
		if err = strictly(content, &a); err == nil && a.Networks == nil {
			err = errors.New("it names no networks")
		}
		stamped, _ = json.Marshal(struct {
			until
			addresses
		}{to, a})
	}
	if err == nil && len(stamped) > maxTold {
		err = errors.New("it is too long")
	}
	if err != nil {
		return nil, fmt.Errorf("the bridge takes no %s: %w", name, err)
	}
	return stamped, nil
}

// strictly reads the JSON of content into v, which has every member of it.
func strictly(content []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(content))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.More() {
		return errors.New("more than one value")
	}
	return nil
}

// tellAddresses is how often addresses that did not change are told
// again, well before they hold no more. It is a variable for the tests.
var tellAddresses = 10 * time.Second

const (
	// tellMemory is how often the memory is told, which always changes.
	tellMemory = 5 * time.Second
	// look is how often a change of the addresses is looked for.
	look = time.Second
)

// Told is what the PC tells of itself. Each of its functions reads one
// thing as it is now.
type Told struct {
	// Addresses are the PC's, those of its virtual interfaces among them,
	// each with the prefix length of the network the interface is in: one
	// that says /32 or /128 leaves the devices beside the PC in reach.
	Addresses func() ([]netip.Prefix, error)
	Memory    func() (Memory, error)
}

// Tell tells the Linux t until ctx or the bridge ends: at once, again
// before it holds no more, and within a second of a change of the
// addresses or of the PC's waking. What cannot
// be read is not told, and what was told of it before ends by itself.
func (b *Bridge) Tell(ctx context.Context, t Told) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-b.Done():
			cancel()
		case <-ctx.Done():
		}
	}()
	done := make(chan struct{})
	go func() {
		defer close(done)
		keep(ctx, b, PCMemory, tellMemory, false, func() ([]byte, error) {
			m, err := t.Memory()
			if err != nil {
				return nil, err
			}
			return json.Marshal(m)
		})
	}()
	keep(ctx, b, PCAddresses, tellAddresses, true, func() ([]byte, error) {
		networks, err := t.Addresses()
		if err != nil {
			return nil, err
		}
		return addressesOf(networks)
	})
	<-done
}

// addressesOf is networks as the Linux takes them: an IPv4 address as one
// and none with a zone, for which its readers refuse all of them.
func addressesOf(networks []netip.Prefix) ([]byte, error) {
	a := addresses{Networks: make([]string, 0, len(networks))}
	for _, n := range networks {
		if !n.IsValid() {
			return nil, errors.New("a network of the PC's is none")
		}
		addr, bits := n.Addr().WithZone(""), n.Bits()
		if addr.Is4In6() && bits >= 96 {
			addr, bits = addr.Unmap(), bits-96
		}
		a.Networks = append(a.Networks, netip.PrefixFrom(addr, bits).String())
	}
	slices.Sort(a.Networks)
	a.Networks = slices.Compact(a.Networks)
	return json.Marshal(a)
}

// keep tells name what read answers until ctx ends, each every and, where
// changes says so, on a change.
func keep(ctx context.Context, b *Bridge, name string, every time.Duration, changes bool, read func() ([]byte, error)) {
	var last []byte
	var at time.Time
	failed := false
	tick := time.NewTicker(look)
	defer tick.Stop()
	for {
		// By the wall clock, which goes on while the PC sleeps.
		began := time.Now().Round(0)
		due := began.Sub(at).Abs() >= every
		content, err := last, error(nil)
		if changes && !due {
			content, err = read()
		}
		if err == nil && (due || !bytes.Equal(content, last)) {
			if content, err = b.tell(ctx, name, read); err == nil {
				last, at = content, began
			}
		}
		switch {
		case ctx.Err() != nil:
			return
		case err != nil && !failed:
			b.log.Warn("the PC does not tell of itself", "name", name, "error", err)
		case err == nil && failed:
			b.log.Info("the PC tells of itself again", "name", name)
		}
		failed = err != nil
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// tell says name as it is once the Linux waits for it, and answers what it
// said.
func (b *Bridge) tell(ctx context.Context, name string, read func() ([]byte, error)) (said []byte, err error) {
	err = b.list(ctx, name, func() (int, []byte, error) {
		said, err = read()
		return len(said), said, err
	})
	return said, err
}
