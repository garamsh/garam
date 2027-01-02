// Command body-hold runs Adam's core, or its launcher, on the folder of the one conversation that is
// open: the first process of the core's and of the launcher's container of a body's Pod (ADR 0160
// decision 6).
//
// The adapter names that folder in the file current, which this program only reads. As the name changes
// the program ends and starts anew on the other folder, so no process that had one conversation goes on
// into the next.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/garamsh/garam/bot/internal/conversationfolder"
)

const (
	// programs is where the image has Adam's programs.
	programs = "/usr/libexec/adam/"
	// look is the wait between two readings of current.
	look = 50 * time.Millisecond
	// endWithin is how long a program has to end after it was asked to, and the launcher waits for the
	// core, which ends the parts through it.
	endWithin = 10 * time.Second
	// againMost is the longest wait before a program that ended by itself is started again.
	againMost = 5 * time.Second
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], log)
	stop()
	if err != nil {
		log.Error("body-hold stops", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, log *slog.Logger) error {
	flags := flag.NewFlagSet("body-hold", flag.ContinueOnError)
	part := flags.String("part", "", "core or launcher")
	body := flags.String("body", "", "the body's folder, which holds the conversations'")
	hold := flags.String("hold", "", "the folder in which the adapter names the open conversation")
	wrappers := flags.String("wrappers", "", "the launcher's folder of the wrappers' folders")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *body == "" || *hold == "" {
		return errors.New("--body and --hold are needed")
	}
	h := &holder{body: *body, hold: *hold, log: log}
	switch *part {
	case "core":
		h.command = func(folder string) []string { return []string{programs + "adam-core", "--dir", folder} }
	case "launcher":
		if *wrappers == "" {
			return errors.New("--wrappers is needed for the launcher")
		}
		h.command = func(folder string) []string {
			return []string{programs + "adam-launcher", "--dir", folder, "--wrappers", *wrappers}
		}
		h.before = coreEnded
	default:
		return errors.New("--part is core or launcher")
	}
	h.keep(ctx)

	return nil
}

// holder runs one program at a time, on the folder that current names.
type holder struct {
	body, hold string
	// command is the program and its arguments for a conversation's folder.
	command func(folder string) []string
	// before waits for what has to have ended on folder before the program is asked to, at most until
	// ctx ends. Nil waits for nothing.
	before func(ctx context.Context, folder string)
	log    *slog.Logger
}

// running is a program that was started.
type running struct {
	name   string
	folder string
	cmd    *exec.Cmd
	ended  chan error
}

// keep follows current until ctx ends, and ends the program before it returns.
func (h *holder) keep(ctx context.Context) {
	var now *running
	var refused string
	wait, next := look, time.Time{}
	tick := time.NewTicker(look)
	defer tick.Stop()
	for {
		name, err := conversationfolder.Current(h.hold)
		if err != nil {
			name = ""
		}
		// What is refused is said once.
		if said := fmt.Sprint(err); err != nil && said != refused {
			h.log.Error("current is not followed", "error", err)
			refused = said
		} else if err == nil {
			refused = ""
		}
		if now != nil && now.name != name {
			h.end(now)
			now, wait, next = nil, look, time.Time{}
		}
		if now == nil && name != "" && !time.Now().Before(next) {
			if now, err = h.start(name); err != nil {
				h.log.Error("the program does not start", "error", err)
				wait = min(2*wait, againMost)
				next = time.Now().Add(wait)
			}
		}
		var ended chan error
		if now != nil {
			ended = now.ended
		}
		select {
		case <-ctx.Done():
			if now != nil {
				h.end(now)
			}

			return
		case err := <-ended:
			// The core ends where its launcher is not there yet, or was lost.
			h.log.Warn("the program ended by itself", "error", err)
			now = nil
			wait = min(2*wait, againMost)
			next = time.Now().Add(wait)
		case <-tick.C:
		}
	}
}

func (h *holder) start(name string) (*running, error) {
	folder, err := conversationfolder.Check(h.body, name)
	if err != nil {
		return nil, err
	}
	words := h.command(folder)
	cmd := exec.Command(words[0], words[1:]...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	now := &running{name: name, folder: folder, cmd: cmd, ended: make(chan error, 1)}
	go func() { now.ended <- cmd.Wait() }()

	return now, nil
}

// end asks the program to end, kills it where it does not, and returns once it is gone.
func (h *holder) end(now *running) {
	if h.before != nil {
		ctx, cancel := context.WithTimeout(context.Background(), endWithin)
		h.before(ctx, now.folder)
		cancel()
	}
	_ = now.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-now.ended:
	case <-time.After(endWithin):
		h.log.Error("the program did not end and is killed", "within", endWithin)
		_ = now.cmd.Process.Kill()
		<-now.ended
	}
}

// coreEnded waits until nobody listens on the socket of the core of folder: the core ends the parts
// through the launcher, so the launcher ends after it.
func coreEnded(ctx context.Context, folder string) {
	for ctx.Err() == nil {
		conn, err := net.DialTimeout("unix", filepath.Join(folder, "body.sock"), time.Second)
		if err != nil {
			return
		}
		_ = conn.Close()
		select {
		case <-ctx.Done():
		case <-time.After(look):
		}
	}
}
