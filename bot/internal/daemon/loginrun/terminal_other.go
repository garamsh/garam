//go:build !linux

package loginrun

import (
	"errors"
	"os"
)

// openTerminal refuses: a login run on the host runs on Linux alone, as the host sandbox does.
func openTerminal() (master, terminal *os.File, err error) {
	return nil, nil, errors.New("a login run on the host runs on Linux alone")
}
