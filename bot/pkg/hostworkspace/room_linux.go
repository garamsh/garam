package hostworkspace

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"time"
)

// Serve answers the runners on the socket at path, this account's alone,
// until ctx ends.
func (r *Room) Serve(ctx context.Context, path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	context.AfterFunc(ctx, func() { _ = listener.Close() })
	slots := make(chan struct{}, maxAsking)
	go func() {
		own := ownAccount{Listener: listener, log: r.log}
		for {
			slots <- struct{}{}
			conn, err := own.Accept()
			if errors.Is(err, net.ErrClosed) {
				return
			}
			if err != nil {
				<-slots
				time.Sleep(roomLook)
				continue
			}
			go func() {
				defer func() { <-slots }()
				r.answer(ctx, conn)
			}()
		}
	}()

	return nil
}
