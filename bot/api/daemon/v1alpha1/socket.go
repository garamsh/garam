package v1alpha1

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
)

// SocketPath is the socket a client reaches: the path SocketEnv names, or UserSocket (T-2).
func SocketPath() string {
	if path := os.Getenv(SocketEnv); path != "" {
		return path
	}
	return UserSocket()
}

// UserSocket is the socket's path where none is configured: $XDG_RUNTIME_DIR/garam-bot/api.sock where
// the environment names an absolute XDG_RUNTIME_DIR, as a person's session and their systemd --user
// services do, and DefaultSocket where it names none, as a system service's does (T-2).
func UserSocket() string {
	if runtime := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(runtime) {
		return filepath.Join(runtime, UserDir, SocketName)
	}
	return DefaultSocket
}

// Listen creates the API's socket at path with T-3's modes: 0600, or 0660 with group gid when gid is
// not negative. It creates the socket's directory, mode 0700 (0710 with the group), where none
// exists, and refuses one any other account may write or that an account outside the daemon's and
// the group may enter. It replaces a socket left at path by an earlier start, and nothing else.
func Listen(path string, gid int) (*net.UnixListener, error) {
	dir := filepath.Dir(path)
	dirMode, socketMode := fs.FileMode(0o700), fs.FileMode(0o600)
	if gid >= 0 {
		dirMode, socketMode = 0o710, 0o660
	}
	if err := os.Mkdir(dir, dirMode); err == nil {
		if gid >= 0 {
			if err := os.Chown(dir, -1, gid); err != nil {
				return nil, fmt.Errorf("T-3: give %s to group %d: %w", dir, gid, err)
			}
		}
		// Mkdir's mode is masked by the umask, so it is set again.
		if err := os.Chmod(dir, dirMode); err != nil {
			return nil, fmt.Errorf("T-3: %w", err)
		}
	} else if !errors.Is(err, fs.ErrExist) {
		return nil, fmt.Errorf("T-3: %w", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("T-3: %w", err)
	}
	if !info.IsDir() || info.Mode().Perm()&0o022 != 0 || info.Mode().Perm()&0o001 != 0 ||
		(gid < 0 && info.Mode().Perm()&0o010 != 0) {
		return nil, fmt.Errorf("T-3: %s has mode %v: another account may write or enter it", dir, info.Mode().Perm())
	}
	if existing, err := os.Lstat(path); err == nil {
		if existing.Mode().Type() != fs.ModeSocket {
			return nil, fmt.Errorf("T-3: %s exists and is not a socket", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if gid >= 0 {
		err = os.Chown(path, -1, gid)
	}
	if err == nil {
		err = os.Chmod(path, socketMode)
	}
	if err != nil {
		_ = listener.Close()
		return nil, fmt.Errorf("T-3: %w", err)
	}
	return listener, nil
}

// ErrNoPeer is returned for a connection whose peer the kernel does not name.
var ErrNoPeer = errors.New("the peer's credentials are not readable")

// peerKey is the context key ConnContext stores a connection's peer under.
type peerKey struct{}

// peer is what ConnContext read of a connection's peer.
type peer struct {
	uid int
	err error
}

// ConnContext reads a connection's peer uid from the kernel (T-4). It is an http.Server's ConnContext,
// and Admitted reads what it stored.
func ConnContext(ctx context.Context, conn net.Conn) context.Context {
	uid, err := PeerUID(conn)
	return context.WithValue(ctx, peerKey{}, peer{uid: uid, err: err})
}

// Peer is the uid of the request's connection, as ConnContext read it (T-4).
func Peer(ctx context.Context) (int, bool) {
	p, ok := ctx.Value(peerKey{}).(peer)
	return p.uid, ok && p.err == nil
}

// Admitted reports whether the request's connection, read by ConnContext, is of one of uids (T-4).
func Admitted(ctx context.Context, uids []int) bool {
	p, ok := ctx.Value(peerKey{}).(peer)
	return ok && p.err == nil && slices.Contains(uids, p.uid)
}

// PeerUID is the uid of the process at the other end of conn, a Unix socket's connection (T-4).
func PeerUID(conn net.Conn) (int, error) {
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		return -1, fmt.Errorf("%w: %T is not a Unix socket's connection", ErrNoPeer, conn)
	}
	raw, err := unixConn.SyscallConn()
	if err != nil {
		return -1, err
	}
	uid, readErr := -1, error(nil)
	if err := raw.Control(func(fd uintptr) { uid, readErr = peerUID(fd) }); err != nil {
		return -1, err
	}
	if readErr != nil {
		return -1, fmt.Errorf("%w: %w", ErrNoPeer, readErr)
	}
	return uid, nil
}
