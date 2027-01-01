package holder

import (
	"errors"
	"fmt"
	"strings"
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

// loginsGroup ends the name of the keychain's access group that holds the
// key, which begins with the number of the team that signed.
const loginsGroup = ".sh.garam.desktop.logins"

// loginsGroupOf is the access group of the key among those that a program
// is entitled to. It is named for every read and add: without a name a
// program reads its own groups alone and is told that there is no item,
// and would make a key that opens no disk.
func loginsGroupOf(groups []string) (string, error) {
	var found []string
	for _, g := range groups {
		if strings.HasSuffix(g, loginsGroup) && len(g) > len(loginsGroup) {
			found = append(found, g)
		}
	}
	if len(found) != 1 {
		return "", fmt.Errorf("the program is signed for %d access groups of the logins and not one", len(found))
	}
	return found[0], nil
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
