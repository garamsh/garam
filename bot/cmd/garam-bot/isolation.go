package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/garamsh/garam/bot/internal/isolation"
)

// The limits of what one call that turns isolation off names.
const (
	mostBots     = 100
	mostNameRune = 64
)

// entries are what the two commands write for one account.
type entries interface {
	TurnOff(identities []string) error
	TurnOn(identities []string) error
}

// developerModeFile is the file that started an earlier release's daemon in developer mode (ADR 0078).
// Only root writes it.
const developerModeFile = "/etc/garam-bot/developer-mode"

// newIsolationCommands returns "garam-bot isolation-off" and "isolation-on" (garam ADR-0451
// decisions 3 and 4). They are two verbs because polkit tells actions apart by the first argument
// alone, and only the first asks for a password. They write for the account pkexec or sudo ran them
// for and for no other, take no path, and restart nothing: the daemon looks by itself.
func newIsolationCommands() []*cobra.Command {
	run := func(off bool) func(*cobra.Command, []string) error {
		return func(_ *cobra.Command, args []string) error {
			return setIsolation(off, args, os.Getuid(), os.Getenv, developerModeFile,
				func(uid int) entries { return isolation.New(uid) })
		}
	}

	return []*cobra.Command{
		// A name may begin with "-", so neither command takes a flag.
		{
			Use:                "isolation-off NAME=IDENTITY...",
			Short:              "Let the named Bots run without isolation; run as root",
			DisableFlagParsing: true,
			RunE:               run(true),
		},
		{
			Use:                "isolation-on [NAME=IDENTITY...]",
			Short:              "Isolate the named Bots again; run as root",
			DisableFlagParsing: true,
			RunE:               run(false),
		},
	}
}

// setIsolation turns the isolation of the Bots args name off, or on again, for the account that
// asked, where the caller is root. Either also removes the file of the old developer mode, which would
// open every Bot (decision 27). Turning off removes it first, which only closes; turning on removes
// the named entries first, so that nothing else keeps a Bot open.
func setIsolation(off bool, args []string, caller int, getenv func(string) string, oldMode string,
	of func(uid int) entries) error {
	if caller != 0 {
		return errors.New("only root writes which Bots run without isolation")
	}
	uid, err := askingUID(getenv)
	if err != nil {
		return err
	}
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	identities, err := namedIdentities(args, off)
	if err != nil {
		return err
	}
	removeOldMode := func() error {
		if err := os.Remove(oldMode); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove the developer mode file: %w", err)
		}

		return nil
	}
	if !off {
		err := of(uid).TurnOn(identities)

		return errors.Join(err, removeOldMode())
	}
	if len(identities) == 0 {
		return errors.New("name the Bots to turn isolation off for")
	}
	if err := removeOldMode(); err != nil {
		return err
	}

	return of(uid).TurnOff(identities)
}

// askingUID is the person pkexec names in PKEXEC_UID, or sudo in SUDO_UID, read through getenv.
func askingUID(getenv func(string) string) (int, error) {
	raw := getenv("PKEXEC_UID")
	if raw == "" {
		raw = getenv("SUDO_UID")
	}
	uid, err := strconv.ParseUint(raw, 10, 32)
	if err != nil || uid == 0 || uid == 1<<32-1 {
		return 0, fmt.Errorf("no PKEXEC_UID or SUDO_UID names the person who asks: %q", raw)
	}

	return int(uid), nil
}

// namedIdentities are the identities of args, each NAME=IDENTITY. Where the names are checked, one
// that is no name of a Bot to show is refused. Turning on again checks none: it only closes, and no
// name may stand in its way.
func namedIdentities(args []string, checked bool) ([]string, error) {
	if checked && len(args) > mostBots {
		return nil, fmt.Errorf("%d Bots are more than one call names, which is %d", len(args), mostBots)
	}
	identities := make([]string, len(args))
	for i, arg := range args {
		at := strings.LastIndexByte(arg, '=')
		if checked {
			if at < 1 {
				return nil, fmt.Errorf("%q is not NAME=IDENTITY", arg)
			}
			name := arg[:at]
			if !utf8.ValidString(name) || utf8.RuneCountInString(name) > mostNameRune ||
				strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) {
				return nil, fmt.Errorf("%q is no name to show", name)
			}
		}
		identities[i] = arg[at+1:]
	}

	return identities, nil
}
