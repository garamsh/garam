package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"slices"
	"sync"
	"time"
)

// What the PC tells of itself holds for a moment alone, so that a PC
// that sleeps or ended is not taken for the one it was. The files are
// read by the bots' daemon and proxies and by the gateway, and
// bot/internal/pctold states their form. The Linux says how long each
// holds, by its own clocks and from before it asked the PC: whatever
// time the answer takes is taken off.
//
// A Linux takes no member of a file that it does not know, and its bots
// then reach nothing. What the PC learns to tell later has a name of
// its own.

// holds is how long what is told lasts, the longest its readers take.
const holds = 30 * time.Second

// Memory is the PC's memory in bytes: all of it, and what it can still
// give out.
type Memory struct {
	Total     uint64 `json:"total"`
	Available uint64 `json:"available"`
}

// Disk is the free room of the PC's disk that holds the Linux's, in
// bytes.
type Disk struct {
	Free uint64 `json:"free"`
	// Full has the Linux's daemon hold every bot stopped.
	Full bool `json:"full"`
}

type addresses struct {
	// Networks are the PC's addresses, each with its network's prefix
	// length.
	Networks []string `json:"networks"`
}

// word is what the PC tells of itself as it goes over the bridge.
type word struct {
	// PC is the PC's time since 1970, in seconds.
	PC float64 `json:"pc"`
	// Told is a Memory, a Disk or addresses.
	Told json.RawMessage `json:"told"`
}

// apart is how far the Linux's clock may be from the PC's. A Linux
// whose clock stood still would send with it what goes by the time, a
// login's end and a certificate among it, so until its clock is set it
// knows no address of the PC's and reaches nothing (ADR-0477 decision
// 31).
const apart = 5 * time.Second

// until is to when a file holds, by both clocks of the Linux.
type until struct {
	Until float64 `json:"until"`
	Wall  float64 `json:"wall"`
}

// clocks are two clocks of the Linux at one moment. Where they no
// longer agree, the Linux stood still between.
type clocks struct {
	// up is the uptime, sleep included, and wall the time since 1970.
	up, wall time.Duration
}

// stamp is what the PC said of name by c, and was asked for at asked of
// the uptime, which it holds from. The clock is compared as the answer
// comes, as the PC says its time last: the time that the PC's reading
// takes would hide a clock that is ahead.
func (c clocks) stamp(name string, said []byte, asked time.Duration) ([]byte, error) {
	var w word
	if err := strictly(said, &w); err != nil {
		return nil, fmt.Errorf("the bridge takes no %s: %w", name, err)
	}
	if behind := w.PC - c.wall.Seconds(); math.Abs(behind) > apart.Seconds() {
		return nil, fmt.Errorf("the bridge takes no %s: this clock is %.0f seconds behind the PC's", name, behind)
	}
	content := []byte(w.Told)
	to := until{(asked + holds).Seconds(), (c.wall - (c.up - asked) + holds).Seconds()}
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
	} else if name == PCDisk {
		var d struct {
			Free *uint64 `json:"free"`
			Full bool    `json:"full"`
		}
		if err = strictly(content, &d); err == nil && d.Free == nil {
			err = errors.New("it names no free room")
		}
		if err == nil {
			stamped, _ = json.Marshal(struct {
				until
				Disk
			}{to, Disk{Free: *d.Free, Full: d.Full}})
		}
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

// strictly reads the JSON of content into v, which has every member of
// it.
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

// They are variables for the tests.
var (
	// tellAddresses is how often addresses that did not change are told
	// again, well before they hold no more.
	tellAddresses = 10 * time.Second
	// tellWait bounds one time that something is told, its reading among
	// it.
	tellWait = 10 * time.Second
	// wall is the PC's time since 1970, which goes on while the PC sleeps.
	wall = func() time.Duration { return time.Duration(time.Now().UnixNano()) }
)

const (
	// tellMemory is how often the memory and the disk are told, which
	// always change.
	tellMemory = 5 * time.Second
	// look is how often a change of the addresses is looked for.
	look = time.Second
)

// Told is what the PC tells of itself. Each of its functions reads one
// thing as it is now, and ends with its context.
type Told struct {
	// Addresses are the PC's by the rule that a Linux PC reads its own by
	// (bot ADR 0147, bot/internal/pcaddress): those of every interface,
	// its loopback and its virtual ones among them, each with the prefix
	// length of its network, and each IPv6 network that a route has beside
	// an interface with no gateway, by the system's own making or a
	// router's word. An address of DHCPv6 says /128, and such a route
	// alone names the devices beside the PC. Where one of them cannot be
	// read it is an error, and none is left out in silence.
	Addresses func(context.Context) ([]netip.Prefix, error)
	Memory    func(context.Context) (Memory, error)
	// Disk is nil where none is told.
	Disk func(context.Context) (Disk, error)
}

// Tell tells the Linux t until ctx or the bridge ends: at once, again
// before it holds no more, and within a second of a change of the
// addresses. What cannot be read is not told, and what was told of it
// before ends by itself. One Tell runs at a time.
//
// The PC's clocks and the Linux's stop as it sleeps, so what it told
// would hold after it woke on another network. Before the PC sleeps,
// Pause takes that back. After it wakes, Resume has it told at once,
// which the Linux takes once its clock is set to the PC's.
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
	var done sync.WaitGroup
	done.Go(func() {
		keep(ctx, b, PCMemory, tellMemory, false, func(ctx context.Context) ([]byte, error) {
			m, err := t.Memory(ctx)
			if err != nil {
				return nil, err
			}
			return json.Marshal(m)
		})
	})
	if t.Disk != nil {
		done.Go(func() {
			keep(ctx, b, PCDisk, tellMemory, false, func(ctx context.Context) ([]byte, error) {
				d, err := t.Disk(ctx)
				if err != nil {
					return nil, err
				}
				return json.Marshal(d)
			})
		})
	}
	keep(ctx, b, PCAddresses, tellAddresses, true, func(ctx context.Context) ([]byte, error) {
		networks, err := t.Addresses(ctx)
		if err != nil {
			return nil, err
		}
		return addressesOf(networks)
	})
	done.Wait()
}

// addressesOf is networks as the Linux takes them: an IPv4 address as
// one, for whose IPv6 form its readers refuse all of them.
func addressesOf(networks []netip.Prefix) ([]byte, error) {
	if len(networks) == 0 {
		// Its loopback has one at least.
		return nil, errors.New("the PC names no address of its own")
	}
	a := addresses{Networks: make([]string, 0, len(networks))}
	for _, n := range networks {
		if !n.IsValid() {
			return nil, errors.New("a network of the PC's is none")
		}
		addr, bits := n.Addr(), n.Bits()
		if addr.Is4In6() && bits >= 96 {
			addr, bits = addr.Unmap(), bits-96
		}
		a.Networks = append(a.Networks, netip.PrefixFrom(addr, bits).String())
	}
	slices.Sort(a.Networks)
	a.Networks = slices.Compact(a.Networks)
	return json.Marshal(a)
}

// Pause has Tell tell nothing more, and has the Linux hold no addresses
// of the PC's. An error says that it may still, for as long as they
// hold.
func (b *Bridge) Pause(ctx context.Context) error {
	b.telling.Lock()
	b.paused = true
	b.telling.Unlock()
	// What is on its way has an earlier number, and is dropped if it comes
	// after this.
	return b.Remove(ctx, PCAddresses)
}

// Resume has Tell go on, at once.
func (b *Bridge) Resume() {
	b.telling.Lock()
	defer b.telling.Unlock()
	b.paused = false
	close(b.resumed)
	b.resumed = make(chan struct{})
}

// pausing says whether Tell is paused, and what the next Resume closes.
func (b *Bridge) pausing() (paused bool, resumed <-chan struct{}) {
	b.telling.Lock()
	defer b.telling.Unlock()
	return b.paused, b.resumed
}

// errPaused is what Pause stopped.
var errPaused = errors.New("the PC is about to sleep")

// keep tells name what read answers until ctx ends, each every and,
// where changes says so, on a change. What fails is tried less and less
// often, up to every.
func keep(ctx context.Context, b *Bridge, name string, every time.Duration, changes bool, read func(context.Context) ([]byte, error)) {
	var last []byte
	var at time.Duration
	told, wait := false, look
	for {
		paused, resumed := b.pausing()
		if paused {
			select {
			case <-ctx.Done():
				return
			case <-resumed:
			}
			told = false
			continue
		}
		began := wall()
		due := !told || (began-at).Abs() >= every
		once, cancel := context.WithTimeout(ctx, tellWait)
		content, err := last, error(nil)
		if changes && !due {
			content, err = read(once)
		}
		if err == nil && (due || !bytes.Equal(content, last)) {
			if content, err = b.tell(once, name, read); err == nil {
				last, at, told = content, began, true
			}
		}
		cancel()
		switch failed := wait > look; {
		case ctx.Err() != nil:
			return
		case errors.Is(err, errPaused):
			told = false
			continue
		case err != nil:
			if !failed {
				b.log.Warn("the PC does not tell of itself", "name", name, "error", err)
			}
			wait = min(wait*2, every)
		default:
			if failed {
				b.log.Info("the PC tells of itself again", "name", name)
			}
			wait = look
		}
		select {
		case <-ctx.Done():
			return
		case <-resumed:
			told = false
		case <-time.After(wait):
		}
	}
}

// tell says name as it is once the Linux waits for it, and answers what
// it said.
func (b *Bridge) tell(ctx context.Context, name string, read func(context.Context) ([]byte, error)) (said []byte, err error) {
	err = b.say(ctx, name, func() (list, error) {
		b.telling.Lock()
		paused, number := b.paused, b.said.Add(1)
		b.telling.Unlock()
		if paused {
			return list{}, errPaused
		}
		if said, err = read(ctx); err != nil {
			return list{}, err
		}
		content, err := json.Marshal(word{PC: wall().Seconds(), Told: said})
		return list{name: name, number: number, content: content}, err
	})
	return said, err
}
