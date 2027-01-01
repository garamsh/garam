package holder

import (
	"errors"
	"fmt"
)

var (
	// ErrNoKey is a PC that keeps no key of the logins yet.
	ErrNoKey = errors.New("no key of the logins is kept")
	// ErrKeyThere is a key that is kept already.
	ErrKeyThere = errors.New("a key of the logins is kept already")
)

// Keys keeps the key of the logins on the PC (ADR-0477 decision 38).
type Keys interface {
	// Read is ErrNoKey where none is kept, and no other error says that.
	Read() ([]byte, error)
	// Add keeps key where none is, and is ErrKeyThere otherwise.
	Add(key []byte) error
}

// KeyIn is the key that k keeps, made now where it keeps none. A key
// that cannot be read is not made anew: the disk opens by no other.
func KeyIn(k Keys) (Key, error) {
	kept, err := k.Read()
	if errors.Is(err, ErrNoKey) {
		made := NewKey()
		err = k.Add(made.Bytes())
		if err == nil {
			return made, nil
		}
		if errors.Is(err, ErrKeyThere) {
			kept, err = k.Read()
		}
	}
	if err != nil {
		return Key{}, fmt.Errorf("read the key of the logins: %w", err)
	}
	return KeyOf(kept)
}
