package bridge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// maxList bounds one list, as the largest of the gateway's is
// (egresssocket).
const maxList = 1 << 17

// maxTold bounds what the PC tells of itself, as those who read it do.
const maxTold = 1 << 16

// What the PC tells of itself, each a list that holds for a moment
// alone (told.go).
const (
	// PCAddresses are read by the daemon, each runner's proxy and the
	// gateway.
	PCAddresses = "pc-addresses"
	// PCMemory is read by the daemon and the runners.
	PCMemory = "pc-memory"
	// PCDisk is read by the daemon.
	PCDisk = "pc-disk"
)

// workspace is the gateway's id of a bot's workspace (egresssocket.ID).
const workspace = `w[0-9a-f]{24}`

var (
	// gatewayList is every name of the gateway's lists, those of the
	// workspace of a bot among them.
	gatewayList = regexp.MustCompile(`^(models-listed|` + workspace + `\.(hosts|ca|models|llm))$`)
	aWorkspace  = regexp.MustCompile(`^` + workspace + `$`)
)

// IsGatewayList says whether name is one of the lists that a Folder gives.
func IsGatewayList(name string) bool { return gatewayList.MatchString(name) }

// link ends the name of a list that is a workspace's id: that
// workspace's LLM socket is the one of the list's own too.
const link = ".llm"

// removed is the size said of a list that is to be there no more.
const removed = -1

// Files takes a list and puts it whole in the place of the one before, or
// removes it. The PC numbers what it says, and what comes after a later one
// of the same name, as one that was given up may, is dropped. What the PC
// tells of itself goes to the folder told, and every other list to the
// folder gateway.
func Files(told, gateway string) Target {
	f := &files{told: told, gateway: gateway, latest: map[string]uint64{}}
	return func(_ context.Context, c net.Conn) error {
		var since clocks
		return receive(c, func(name string) (err error) {
			if !isTold(name) && !gatewayList.MatchString(name) {
				return fmt.Errorf("%w: no list is called %q", ErrRefused, name)
			}
			// Before the PC is asked: what it says is as old as this at most.
			since, err = now()
			return err
		}, func(l list) error { return f.put(l, since) })
	}
}

func isTold(name string) bool { return name == PCAddresses || name == PCMemory || name == PCDisk }

// list is one list as it is said.
type list struct {
	name string
	// number is later for what was said later.
	number  uint64
	remove  bool
	content []byte
}

// receive takes a list from c. The one who says it names it first, reads
// what it is only once ready let the name pass, and is answered once put
// did. An ErrRefused of either is a name that is not known.
func receive(c net.Conn, ready func(name string) error, put func(list) error) error {
	answered := func(err error) error {
		answer := byte(joined)
		switch {
		case errors.Is(err, ErrRefused):
			answer = refused
		case err != nil:
			answer = notTaken
		}
		_, writeErr := c.Write([]byte{answer})
		return errors.Join(err, writeErr)
	}
	name, err := readLine(c)
	if err != nil {
		return err
	}
	if err := answered(ready(name)); err != nil {
		return err
	}
	l, err := content(c, name)
	if err == nil {
		err = put(l)
	}
	return answered(err)
}

func content(c net.Conn, name string) (list, error) {
	line, err := readLine(c)
	if err != nil {
		return list{}, err
	}
	numberText, sizeText, _ := strings.Cut(line, " ")
	number, err := strconv.ParseUint(numberText, 10, 64)
	size, sizeErr := strconv.Atoi(sizeText)
	if err != nil || sizeErr != nil || size < removed || size > maxList {
		return list{}, fmt.Errorf("the bridge takes no list %s of %q", name, line)
	}
	l := list{name: name, number: number, remove: size == removed, content: make([]byte, max(size, 0))}
	if _, err := io.ReadFull(c, l.content); err != nil {
		return list{}, fmt.Errorf("read a list: %w", err)
	}
	return l, nil
}

type files struct {
	told, gateway string
	mu            sync.Mutex
	// latest is the number of the last of each name.
	latest map[string]uint64
}

// put has the folder hold l, which the PC was asked for at since.
func (f *files) put(l list, since clocks) error {
	dir := f.gateway
	if isTold(l.name) {
		dir = f.told
		if !l.remove {
			said, err := now()
			if err != nil {
				return err
			}
			stamped, err := said.stamp(l.name, l.content, since.up)
			if err != nil {
				return err
			}
			l.content = stamped
		}
	}
	path := filepath.Join(dir, l.name)
	f.mu.Lock()
	defer f.mu.Unlock()
	if l.number <= f.latest[l.name] {
		return fmt.Errorf("the list %s was said again since", l.name)
	}
	f.latest[l.name] = l.number
	switch {
	case strings.HasSuffix(l.name, link):
		return putLink(path, l)
	case l.remove:
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove a list: %w", err)
		}
		return nil
	}
	return replace(path, l.content)
}

// putLink makes path a link to the LLM socket of the workspace l says, or
// removes the link. A socket there is the gateway's and stays.
func putLink(path string, l list) error {
	info, err := os.Lstat(path)
	is := err == nil && info.Mode().Type() == fs.ModeSymlink
	switch {
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("link a workspace: %w", err)
	case l.remove && !is:
		return nil
	case l.remove:
		return os.Remove(path)
	case !aWorkspace.Match(l.content):
		return fmt.Errorf("link a workspace: %q is none", l.content[:min(len(l.content), maxLine)])
	case err == nil && !is:
		return errors.New("link a workspace: it has a socket of its own")
	}
	beside := path + ".new"
	if err := os.Remove(beside); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("link a workspace: %w", err)
	}
	if err := errors.Join(os.Symlink(string(l.content)+link, beside), os.Rename(beside, path)); err != nil {
		return fmt.Errorf("link a workspace: %w", err)
	}
	return nil
}

// replace writes content beside path and renames it there, so that a
// reader has one list or the other whole.
func replace(path string, content []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("write a list: %w", err)
	}
	_, err = f.Write(content)
	err = errors.Join(err, f.Close())
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		return fmt.Errorf("write a list: %w", errors.Join(err, os.Remove(f.Name())))
	}
	return nil
}

// Put has the other side hold content as the list name.
func (b *Bridge) Put(ctx context.Context, name string, content []byte) error {
	return b.give(ctx, list{name: name, number: b.said.Add(1), content: content})
}

// Remove has the other side hold no list name.
func (b *Bridge) Remove(ctx context.Context, name string) error {
	return b.give(ctx, list{name: name, number: b.said.Add(1), remove: true})
}

// give says l, which has its number from when it was decided, however
// long the other side takes to ask for it.
func (b *Bridge) give(ctx context.Context, l list) error {
	return b.say(ctx, l.name, func() (list, error) { return l, nil })
}

// say says the list name, which read answers once the other side waits
// for it.
func (b *Bridge) say(ctx context.Context, name string, read func() (list, error)) error {
	c, err := b.Dial(ctx, Lists)
	if err != nil {
		return err
	}
	return send(ctx, c, name, read)
}

// send says the list name over c, which it closes, to a receive.
func send(ctx context.Context, c net.Conn, name string, read func() (list, error)) error {
	defer func() { _ = c.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	word := func(text string) error {
		answer := make([]byte, 1)
		_, err := io.WriteString(c, text)
		if err == nil {
			_, err = io.ReadFull(c, answer)
		}
		if err == nil && answer[0] == refused {
			err = ErrRefused
		} else if err == nil && answer[0] != joined {
			err = ErrNotTaken
		}
		if err != nil {
			return fmt.Errorf("give the list %s over the bridge: %w", name, err)
		}
		return nil
	}
	if err := word(name + "\n"); err != nil {
		return err
	}
	l, err := read()
	if err != nil {
		return err
	}
	size := len(l.content)
	if l.remove {
		size = removed
	}
	return word(fmt.Sprintf("%d %d\n%s", l.number, size, l.content))
}
