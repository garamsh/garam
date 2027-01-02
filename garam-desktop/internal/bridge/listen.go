package bridge

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
)

// Ours is why folder is not one of the system's or this account's own that
// gives others none of the rights in closed.
func Ours(folder string, closed fs.FileMode) error { return ours(folder, closed) }

// Listen serves a Unix socket at path, in a folder that this account
// alone opens, in the place of one of an earlier bridge. It is renamed over
// that one, so that no program finds the path without a socket meanwhile.
func Listen(ctx context.Context, path string) (net.Listener, error) {
	if err := Ours(filepath.Dir(path), 0o077); err != nil {
		return nil, fmt.Errorf("the folder of a socket: %w", err)
	}
	beside := path + "." + strconv.Itoa(os.Getpid())
	if err := os.Remove(beside); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("remove the socket of a bridge that was cut off: %w", err)
	}
	l, err := (&net.ListenConfig{}).Listen(ctx, "unix", beside)
	if err != nil {
		return nil, fmt.Errorf("serve a socket of the bridge: %w", err)
	}
	// By the time this ends, the path may be the socket of a later bridge.
	if u, ok := l.(*net.UnixListener); ok {
		u.SetUnlinkOnClose(false)
	}
	if err := os.Chmod(beside, 0o600); err != nil {
		return nil, errors.Join(fmt.Errorf("narrow a socket of the bridge: %w", err), l.Close(), os.Remove(beside))
	}
	if err := os.Rename(beside, path); err != nil {
		return nil, errors.Join(fmt.Errorf("put a socket of the bridge in its place: %w", err), l.Close(), os.Remove(beside))
	}
	return l, nil
}
