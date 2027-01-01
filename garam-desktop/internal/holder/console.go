package holder

import (
	"fmt"
	"os"
	"sync"
	"time"
)

// keeps is how much of what a Linux writes at its console is kept.
const keeps = 64 << 10

// Console takes what a Linux writes before its own log runs, and keeps the
// last of it alone: the Linux may write without end.
type Console struct {
	in, out *os.File
	read    chan struct{}

	mu   sync.Mutex
	last []byte
}

// NewConsole returns one that Close ends.
func NewConsole() (*Console, error) {
	out, in, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("make the console of garam's Linux: %w", err)
	}
	c := &Console{in: in, out: out, read: make(chan struct{})}
	go func() {
		defer close(c.read)
		defer func() { _ = out.Close() }()
		more := make([]byte, 4<<10)
		for {
			n, err := out.Read(more)
			c.keep(more[:n])
			if err != nil {
				return
			}
		}
	}()
	return c, nil
}

func (c *Console) keep(more []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.last = append(c.last, more...)
	if over := len(c.last) - keeps; over > 0 {
		c.last = append(c.last[:0], c.last[over:]...)
	}
}

// Last is the end of what the Linux wrote.
func (c *Console) Last() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return string(c.last)
}

// closing is how long Close waits for the end of what was written.
const closing = 100 * time.Millisecond

// Close returns once all that was written is kept. The Linux runs no more
// by then, but macOS has the console open until its machine is collected, so
// the end is not waited for longer than closing.
func (c *Console) Close() error {
	err := c.in.Close()
	_ = c.out.SetReadDeadline(time.Now().Add(closing)) // Windows has none, nor who holds it
	<-c.read
	return err
}
