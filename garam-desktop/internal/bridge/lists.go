package bridge

import (
	"context"
	"errors"
	"fmt"
	"io"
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

// maxAddresses bounds the PC's addresses, as those who read them do.
const maxAddresses = 1 << 16

// PCAddresses is the name of the PC's addresses among the lists, which
// the daemon, each runner's proxy and the gateway read.
const PCAddresses = "pc-addresses"

// listName is every name a list has: the PC's addresses, or one of the
// gateway's for the workspace of a bot.
var listName = regexp.MustCompile(`^(` + PCAddresses + `|models-listed|w[0-9a-f]{24}\.(hosts|ca|models))$`)

// removed is the size said of a list that is to be there no more.
const removed = -1

// Files takes a list and puts it whole in the place of the one before, or
// removes it. The PC numbers what it says, and what comes after a later one
// of the same name, as one that was given up may, is dropped. The PC's addresses go to the folder told, and every other
// list to the folder gateway.
func Files(told, gateway string) Target {
	f := &files{told: told, gateway: gateway, latest: map[string]uint64{}}
	return func(_ context.Context, c net.Conn) error {
		err := f.take(c)
		answer := byte(joined)
		if err != nil {
			answer = refused
		}
		_, writeErr := c.Write([]byte{answer})
		return errors.Join(err, writeErr)
	}
}

type files struct {
	told, gateway string
	mu            sync.Mutex
	// latest is the number of the last of each name.
	latest map[string]uint64
}

func (f *files) take(c net.Conn) error {
	line, err := readLine(c)
	if err != nil {
		return err
	}
	name, rest, _ := strings.Cut(line, " ")
	sizeText, numberText, _ := strings.Cut(rest, " ")
	size, err := strconv.Atoi(sizeText)
	number, numberErr := strconv.ParseUint(numberText, 10, 64)
	if err != nil || numberErr != nil || !listName.MatchString(name) || size < removed || size > largest(name) {
		return fmt.Errorf("the bridge takes no list %q", line)
	}
	dir := f.gateway
	if name == PCAddresses {
		dir = f.told
	}
	path := filepath.Join(dir, name)
	content := make([]byte, max(size, 0))
	if _, err := io.ReadFull(c, content); err != nil {
		return fmt.Errorf("read a list: %w", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if number <= f.latest[name] {
		return fmt.Errorf("the list %s was said again since", name)
	}
	f.latest[name] = number
	if size == removed {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove a list: %w", err)
		}
		return nil
	}
	return replace(path, content)
}

func largest(name string) int {
	if name == PCAddresses {
		return maxAddresses
	}
	return maxList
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
	return b.list(ctx, name, len(content), content)
}

// Remove has the other side hold no list name.
func (b *Bridge) Remove(ctx context.Context, name string) error {
	return b.list(ctx, name, removed, nil)
}

func (b *Bridge) list(ctx context.Context, name string, size int, content []byte) error {
	said := fmt.Sprintf("%s %d %d\n%s", name, size, b.said.Add(1), content)
	c, err := b.Dial(ctx, Lists)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	answer := make([]byte, 1)
	_, err = io.WriteString(c, said)
	if err == nil {
		_, err = io.ReadFull(c, answer)
	}
	if err != nil {
		return fmt.Errorf("give a list over the bridge: %w", err)
	}
	if answer[0] != joined {
		return fmt.Errorf("give a list over the bridge: %w", ErrRefused)
	}
	return nil
}
