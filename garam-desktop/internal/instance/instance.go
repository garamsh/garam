// Package instance keeps one app running for an account on a system with
// no session bus (ADR-0477): the first launch holds a lock in a folder
// of the account's own and listens beside it, and a later launch hands
// it its command line and ends.
//
// The lock is taken before anything opens the hub or asks for the
// keyring, which a launch that ends must never do.
package instance

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// The names of the two files in the folder.
const (
	lockName   = "instance.lock"
	socketName = "instance.sock"
)

// limit is how much of a later launch's command line is read.
const limit = 64 << 10

// Claim makes this launch the one app of dir, or hands args to the app
// that is it, waiting wait at most for that app to take them. handed
// says that the launch is then over. take is given the command line of
// every later launch, for as long as release is not called.
func Claim(dir string, args []string, wait time.Duration, take func([]string)) (handed bool, release func(), err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, nil, fmt.Errorf("make the folder of the single instance: %w", err)
	}
	lock, err := os.OpenFile(filepath.Join(dir, lockName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return false, nil, fmt.Errorf("open the single instance's lock: %w", err)
	}
	socket := filepath.Join(dir, socketName)
	first, err := tryLock(lock)
	if err != nil || !first {
		closed := lock.Close()
		if err != nil {
			return false, nil, fmt.Errorf("lock the single instance: %w", errors.Join(err, closed))
		}
		if err := hand(socket, args, wait); err != nil {
			return false, nil, fmt.Errorf("garam is already running and did not answer: %w", err)
		}
		return true, nil, nil
	}
	// A socket left by an app that ended is in the way of a new one.
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, nil, errors.Join(fmt.Errorf("remove the last run's socket: %w", err), lock.Close())
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return false, nil, errors.Join(fmt.Errorf("listen for later launches: %w", err), lock.Close())
	}
	go func() {
		serve(listener, wait, take)
		// The lock is held for as long as the app listens.
		runtime.KeepAlive(lock)
	}()
	return false, func() {
		// The lock goes last, so the next app finds no socket in use.
		_ = listener.Close()
		_ = lock.Close()
	}, nil
}

func serve(listener net.Listener, wait time.Duration, take func([]string)) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		go func() {
			defer func() { _ = conn.Close() }()
			if conn.SetDeadline(time.Now().Add(wait)) != nil {
				return
			}
			line := bufio.NewScanner(conn)
			line.Buffer(nil, limit)
			var args []string
			if !line.Scan() || json.Unmarshal(line.Bytes(), &args) != nil {
				return
			}
			take(args)
			_, _ = conn.Write([]byte("\n"))
		}()
	}
}

// hand gives args to the app that listens at socket, and waits for one
// that holds the lock and does not listen yet.
func hand(socket string, args []string, wait time.Duration) error {
	line, err := json.Marshal(args)
	if err != nil {
		return err
	}
	until := time.Now().Add(wait)
	var conn net.Conn
	for {
		conn, err = net.DialTimeout("unix", socket, wait)
		if err == nil {
			break
		}
		if time.Now().After(until) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(until); err != nil {
		return err
	}
	if _, err := conn.Write(append(line, '\n')); err != nil {
		return err
	}
	_, err = bufio.NewReader(conn).ReadByte()
	return err
}
