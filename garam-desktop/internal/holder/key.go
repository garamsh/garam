package holder

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"time"
)

const (
	// keyPort is the vsock port at which the Linux takes the key of the
	// logins once in a start, and keyHello the version of how
	// (packaging/linux-system/README.md).
	keyPort  = 478
	keyHello = "garam-logins 1\n"
	keySize  = 64
	// What the Linux answers.
	opened     = "opened\n"
	unreadable = "unreadable\n"
	failed     = "failed\n"
	// keyLimit is how long the Linux may take from its start until the disk
	// is open. A new disk is made ready in it.
	keyLimit = time.Minute
	// keyAnswer bounds what is read of its answer.
	keyAnswer = 64
)

// ErrLogins is a disk of the logins that the key does not open, or that is
// none. It is left as it is, and the person signs in again on another. No
// other error says anything of the disk, which then stays where it is.
var ErrLogins = errors.New("the key does not open the disk of the logins")

// Key opens the disk of the logins. Whoever prints one sees none of it. fmt
// calls no method of a field that is not exported, and by some verbs follows a
// pointer there to the bytes. Of a function it says where it is.
type Key struct{ bytes func() []byte }

// NewKey returns a random one.
func NewKey() Key {
	b := make([]byte, keySize)
	_, _ = rand.Read(b) // it never fails
	return Key{func() []byte { return b }}
}

// KeyOf returns the key that Bytes gave.
func KeyOf(b []byte) (Key, error) {
	if len(b) != keySize {
		return Key{}, fmt.Errorf("a key of the logins has %d bytes and not %d", keySize, len(b))
	}
	b = bytes.Clone(b)
	return Key{func() []byte { return b }}, nil
}

// Bytes are what the keychain keeps of k.
func (k Key) Bytes() []byte { return bytes.Clone(k.bytes()) }

// Format implements fmt.Formatter.
func (Key) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, "a key") }

// MarshalText implements encoding.TextMarshaler, for a log in JSON.
func (Key) MarshalText() ([]byte, error) { return []byte("a key"), nil }

// open gives m's Linux the key, and returns once the disk is open.
func (k *Key) open(ctx context.Context, m Machine) error {
	ctx, cancel := context.WithTimeout(ctx, keyLimit)
	defer cancel()
	for {
		answer, err := k.give(ctx, m)
		switch {
		case err == nil && answer == opened:
			return nil
		case err == nil && answer == unreadable:
			return ErrLogins
		case err == nil && answer == failed:
			return errors.New("give the key of the logins: the Linux did not open their disk, and the key may fit it")
		case err == nil:
			// Nothing is known of what it did with the key.
			return fmt.Errorf("give the key of the logins: the Linux answers %q", answer)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("give the key of the logins: %w", errors.Join(ctx.Err(), err))
		case <-m.Done():
			return fmt.Errorf("give the key of the logins: %w", errors.Join(ErrStopped, err))
		case <-time.After(joinAgain):
		}
	}
}

// give says the key once. An error is a Linux that did not hear it, or did
// not say so.
func (k *Key) give(ctx context.Context, m Machine) (string, error) {
	trying, cancel := context.WithTimeout(ctx, joinLimit)
	defer cancel()
	c, err := m.Connect(trying, keyPort)
	if err != nil {
		return "", err
	}
	defer func() { _ = c.Close() }()
	defer context.AfterFunc(ctx, func() { _ = c.Close() })()
	if _, err := c.Write(append([]byte(keyHello), k.bytes()...)); err != nil {
		return "", err
	}
	return bufio.NewReader(io.LimitReader(c, keyAnswer)).ReadString('\n')
}
