// Package guest is the host sandbox's guest helper (ADR-0220): the program a workspace of
// hostworkspace runs, in two stages.
//
// "net" runs first, as root of a user namespace of its own that owns a network namespace with no
// interface but loopback. It brings loopback up, lets an unprivileged process bind a port below
// 1024 in that namespace, as a container's does, has the kernel follow no link in the login folder the
// workspace shares with others, and replaces itself with the bubblewrap that builds
// the workspace's mounts, maps the daemon's account back as its only user and refuses the workspace the
// kernel's key calls.
//
// "serve" runs inside that bubblewrap. It confines itself with Landlock, so that it and everything it
// starts write under the workspace's own folders alone, and starts itself again in its place, so that
// all of its threads hold one Landlock domain (confineAndRestart). It then starts the workspace's
// entrypoint, and serves the provider's calls on the listener it inherits: a command (Exec), a file
// (ReadFile, WriteFile), a connection to a port on the sandbox's loopback (Dial), and a stop. Where
// the workspace may send out, it also listens on the sandbox's loopback at ProxyPort and joins each
// connection to the provider's egress proxy on the host, which allows what the workspace's rules
// allow. A sandbox on the host's network listens at a port of the kernel's choice instead, where a
// connection shows a word made for that run before it is joined (--proxy-word).
//
// "run" takes serve's place in the sandbox hostworkspace.Sandbox.Check builds, which holds no
// workspace and sends nothing out: it confines itself and starts itself again the same way, and runs
// one command on its own standard streams, ending with the command's exit code.
//
// "prepare", "set-aside", "records", "copy-records", "bundle", "clone",
// "fetch-branch", "pack", "place" and "unsaved" are no stages but commands the run stage runs,
// each on folders a Bot could have written in, in a sandbox that shows those folders alone: they ready
// a workspace's folders and the login it runs on (PrepareRequest), take everything but the login out of
// an account's folder (SetAsideRequest), and find and copy the records an engine kept of its runs
// (RecordsRequest, CopyRequest), say what of a home is nowhere else (UnsavedRequest), and carry a
// repository from one home to another (BundleRequest,
// CloneRequest), and between a home and GitHub (GitHubDownloadRequest, GitHubUploadRequest).
package guest

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// ProxyPort is the port on the loopback of a sandbox with a network of its own where the egress proxy is
// reached, which the workspace's HTTP_PROXY and HTTPS_PROXY name.
const ProxyPort = 3128

// FencedVariable is set to "1" in the environment of what the serve
// stage starts where it was asked to confine itself with Landlock inside
// the sandbox, and is unset where it was not, so that no other caller can
// claim it. Landlock is best effort, so "1" is set also where the kernel
// applies it in part or not at all: bubblewrap is the wall that holds.
// An adapter may then leave an engine's own sandbox off.
const FencedVariable = "GARAM_BOT_FENCED"

// ListenFD is the descriptor of the listener the helper serves the provider on, which it inherits.
const ListenFD = 3

// Main runs the stage args name and returns the process's exit code.
func Main(args []string, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: sandbox-guest net [flags] -- <bwrap> <args>... | serve [flags] [-- <entrypoint>...] | run [flags] -- <command>... | prepare | set-aside | records | copy-records | bundle | clone | fetch-branch | pack | place | unsaved")
		return 2
	}
	err := unreadable()
	if err != nil {
		fmt.Fprintln(stderr, "sandbox-guest:", err)
		return 1
	}
	switch args[0] {
	case "net":
		err = network(args[1:])
	case "serve":
		err = serve(args[1:])
	case "run":
		err = run(args[1:])
	case "prepare", "set-aside", "records", "copy-records", "bundle", "clone", "fetch-branch", "pack", "place", "unsaved",
		"github-download", "github-apply", "github-upload":
		err = folders(args[0], os.Stdin, os.Stdout)
	default:
		err = fmt.Errorf("unknown stage %q", args[0])
	}
	if err == nil {
		return 0
	}
	var exit exitError
	if errors.As(err, &exit) {
		// The command's exit code is its own answer, and its standard error is the caller's.
		if args[0] != "run" {
			fmt.Fprintln(stderr, "sandbox-guest:", err)
		}
		return int(exit)
	}
	fmt.Fprintln(stderr, "sandbox-guest:", err)

	return 1
}

// exitError ends the helper with the entrypoint's exit code.
type exitError int

func (e exitError) Error() string { return fmt.Sprintf("the entrypoint exited %d", int(e)) }

// stdio is where the stages write what they log: the workspace's log, which the provider keeps.
var stdio io.Writer = os.Stderr

// ExecRequest is the body of POST /exec.
type ExecRequest struct {
	Command []string      `json:"command"`
	Stdin   []byte        `json:"stdin,omitempty"`
	Timeout time.Duration `json:"timeout,omitempty"`
}

// ExecResult is its answer. TimedOut says the command outlived the request's timeout and was ended,
// and then the rest is what it had written.
type ExecResult struct {
	ExitCode int32  `json:"exitCode"`
	Stdout   []byte `json:"stdout"`
	Stderr   []byte `json:"stderr"`
	TimedOut bool   `json:"timedOut,omitempty"`
}

// The statuses a file call answers beside 200 and 204, which the provider maps to interface 3's
// sentinels.
const (
	// StatusFileNotFound is a read of a path that holds no file (FILE-2).
	StatusFileNotFound = http.StatusNotFound
	// StatusLink is a write or a bounded read whose path passes through a link (FILE-3, READ-1).
	StatusLink = http.StatusConflict
	// StatusTooLarge is a bounded read of a file longer than its limit (READ-1).
	StatusTooLarge = http.StatusRequestEntityTooLarge
	// StatusUnsupported is a write the kernel cannot make while following no link.
	StatusUnsupported = http.StatusNotImplemented
)
