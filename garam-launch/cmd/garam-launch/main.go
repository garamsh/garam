// Command garam-launch is what the package installs as
// /usr/bin/garam-desktop and /usr/bin/garam-bot (ADR-0395). It picks the
// version to run, makes the person's data fit it, and becomes that
// program. Under its own name it takes the verbs of its usage.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/garamsh/garam/garam-launch/internal/launch"
	"github.com/garamsh/garam/lib/versions"
)

func main() {
	if err := run(filepath.Base(os.Args[0]), os.Args); err != nil {
		fmt.Fprintln(os.Stderr, "garam-launch:", err)
		os.Exit(1)
	}
}

func run(name string, args []string) error {
	places, own := places(os.Getenv, os.UserHomeDir)
	l := launch.NewLauncher(places, launch.Linux{}, time.Now)
	switch name {
	case versions.App, versions.Daemon:
		exe, err := os.Executable()
		if err != nil {
			return fmt.Errorf("find the program that runs: %w", err)
		}
		if err := may(name, exe, os.Geteuid()); err != nil {
			return err
		}
		program, err := pick(l, name, args, places, own && os.Getuid() != 0)
		if err != nil {
			return err
		}
		if name == versions.App {
			tellBefore(os.Getenv(launch.EnvHandover))
		}
		return become(program, args)
	}
	return verb(l, args[1:], os.Stdout)
}

// may says whether the program at exe may start what it was called as,
// for the user euid. The name a program is called by is the caller's to
// choose, so the file that runs has to bear it too, and the app never
// runs as root: a rule of polkit that lets one verb of garam-bot run as
// root starts nothing else.
func may(name, exe string, euid int) error {
	if filepath.Base(exe) != name {
		return fmt.Errorf("%s was called as %s, which it is not", exe, name)
	}
	if name == versions.App && euid == 0 {
		return errors.New("the app does not run as root")
	}
	return nil
}

// places are the installed ones of the person the environment names, and
// whether it names one.
func places(getenv func(string) string, home func() (string, error)) (launch.Places, bool) {
	folder := func(name string, under ...string) string {
		if dir := getenv(name); filepath.IsAbs(dir) {
			return dir
		}
		dir, err := home()
		if err != nil || !filepath.IsAbs(dir) {
			return ""
		}
		return filepath.Join(append([]string{dir}, under...)...)
	}
	data, state := folder("XDG_DATA_HOME", ".local", "share"), folder("XDG_STATE_HOME", ".local", "state")
	return launch.SystemPlaces(data, state), data != "" && state != ""
}

// pick answers what a start runs. A version is picked for the app, the
// keeper of its egress gateway, the person's own daemon and its
// runners, each started as a person. Every other command is the
// package's: those of pkexec are root's.
func pick(l *launch.Launcher, name string, args []string, places launch.Places, own bool) (launch.Program, error) {
	program := l.PackageProgram(name)
	if !own {
		return program, nil
	}
	var picked launch.Program
	var err error
	switch {
	case len(args) > 1 && args[1] == "--version":
		// It says its version and runs nothing that a trial counts.
		return program, nil
	case name == versions.App && len(args) > 1 && args[1] == "egress-keeper":
		// The app wrote it before it started the unit.
		picked, err = l.Keeper(namedIn(args))
	case name == versions.App:
		if os.Getenv(launch.EnvHandover) != "" {
			l.Follows(os.Getppid(), os.Getenv(launch.EnvUndoes))
		}
		picked, err = l.Start(launch.App)
	case len(args) > 1 && args[1] == "daemon" && flag(args[2:], "state-dir") == places.DaemonData:
		picked, err = l.Start(launch.Daemon)
	case len(args) > 1 && args[1] == "workspace-runner":
		// The daemon did the same.
		picked, err = l.Runner(namedIn(args))
	default:
		return program, nil
	}
	if err != nil && !errors.Is(err, launch.ErrData) {
		// Whatever the launcher cannot read, the package's version runs.
		fmt.Fprintf(os.Stderr, "garam-launch: the package's version runs: %v\n", err)
		return program, nil
	}
	return picked, err
}

// namedIn answers the version that the folder of --dir names.
func namedIn(args []string) string {
	raw, _ := os.ReadFile(filepath.Join(flag(args[2:], "dir"), "version"))
	return strings.TrimSpace(string(raw))
}

// flag answers the last value args give the flag name.
func flag(args []string, name string) string {
	value := ""
	for i, arg := range args {
		if given, ok := strings.CutPrefix(arg, "--"+name+"="); ok {
			value = given
		} else if arg == "--"+name && i+1 < len(args) {
			value = args[i+1]
		}
	}
	return value
}

// tellBefore says to the app that started this launcher, whose end of
// the pair is the descriptor fd names, that the version picked begins
// now. The descriptor goes on to that version. One that is not told
// goes by its longest wait.
func tellBefore(fd string) {
	if fd == "" {
		return
	}
	n, err := strconv.Atoi(fd)
	if err == nil {
		_, err = syscall.Write(n, []byte(launch.Begins))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "garam-launch: the app before is not told that the next begins: %v\n", err)
	}
}

// become replaces the launcher by the program. What was inherited goes
// on to it unread, and nothing of the launcher's own does.
func become(p launch.Program, args []string) error {
	env := slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, launch.EnvPrefix) })
	if err := syscall.Exec(p.Path, args, append(env, p.Env...)); err != nil { //nolint:gosec // the version picked
		return fmt.Errorf("run %s: %w", p.Path, err)
	}
	return nil
}

const usage = `takes one of
  state                                print what the app goes by, as JSON
  settle                               write down a trial that passed, and tidy
  turn-on garam-desktop|garam-bot <version>  run it from the next start on
  try-again garam-desktop|garam-bot <version>  forget that it was undone
  brought <version>                    drop the downloads before one that lies
                                       whole, which no press turned on
  prune-previous                       for the package: drop the versions it
                                       replaced that nobody goes back to`

func verb(l *launch.Launcher, args []string, out io.Writer) error {
	switch {
	case len(args) == 1 && args[0] == "state":
		report, err := l.Report()
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(report)
	case len(args) == 1 && args[0] == "settle":
		return l.Settle()
	case len(args) == 1 && args[0] == "prune-previous":
		return l.PrunePrevious()
	case len(args) == 2 && args[0] == "brought":
		return l.Brought(args[1])
	case len(args) == 3 && args[0] == "turn-on" && (args[1] == versions.App || args[1] == versions.Daemon):
		return l.TurnOn(launch.Part(args[1]), args[2])
	case len(args) == 3 && args[0] == "try-again" && (args[1] == versions.App || args[1] == versions.Daemon):
		return l.TryAgain(launch.Part(args[1]), args[2])
	}
	return errors.New(usage)
}
