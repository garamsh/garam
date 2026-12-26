// Command garam-install is the one program of garam's that an app has
// run as root, through pkexec and the polkit action sh.garam.update
// (ADR-0395). internal/install says what it believes and what not.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/garamsh/garam/garam-launch/internal/install"
)

const usage = `takes one of
  format   print the format of the package installed: deb, rpm or arch
  install  as root, install the package on the standard input`

func main() {
	// pkexec ends what it ran as the app ends, and a package manager that
	// is cut off leaves the PC with a package half installed.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT, syscall.SIGPIPE)
	// What a package's scripts make is read by everyone, whatever the
	// person's own mask.
	syscall.Umask(0o022)
	i := install.New(install.SystemPlaces(), install.Exec, time.Now)
	if err := run(context.Background(), i, os.Args[1:], os.Geteuid(), os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "garam-install:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, i *install.Installer, args []string, uid int, in io.Reader, out io.Writer) error {
	var said string
	var err error
	switch {
	case len(args) == 1 && args[0] == "format":
		said, err = i.Format(ctx)
	case len(args) == 1 && args[0] == "install" && uid != 0:
		err = errors.New("install is root's")
	case len(args) == 1 && args[0] == "install":
		said, err = i.Install(ctx, in)
	default:
		err = errors.New(usage)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, said)
	return err
}
