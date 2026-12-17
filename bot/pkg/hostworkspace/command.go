package hostworkspace

import (
	"bytes"
	"fmt"
	"strings"
	"time"
)

// SandboxConfig is what builds the sandbox Check runs, outside any workspace.
type SandboxConfig struct {
	// Bwrap is the bubblewrap program. Empty, "bwrap" is looked up on PATH.
	Bwrap string
	// Helper is the program that runs the guest helper's stages (package guest), and HelperArgs come
	// before the stage's name, as for a workspace. Empty, the running program.
	Helper     string
	HelperArgs []string
}

// Sandbox checks that the host builds a sandbox as a workspace's is built: an outer bubblewrap for a
// network namespace with nothing but loopback, and an inner one for its own user, mount, PID, IPC
// and UTS namespaces with every capability dropped, the host's system paths read-only, a private
// /tmp and /run, and Landlock letting it write under /tmp alone.
type Sandbox struct {
	bubblewrap bubblewrap
}

// checkHostname is the host name the checked sandbox has.
const checkHostname = "sandbox"

// NewSandbox returns a Sandbox, refusing a host the host sandbox cannot run on, or a bubblewrap or a
// helper that is not there.
func NewSandbox(cfg SandboxConfig) (*Sandbox, error) {
	if err := checkHost(); err != nil {
		return nil, err
	}
	box, err := findBubblewrap(cfg.Bwrap, cfg.Helper, cfg.HelperArgs)
	if err != nil {
		return nil, err
	}

	return &Sandbox{bubblewrap: box}, nil
}

// checkTimeout bounds Check's one sandbox, which runs a command that ends at once.
const checkTimeout = 30 * time.Second

// Check runs true in a sandbox built as every workspace's is, with the same namespaces, --proc, host
// name and Landlock, and answers what stopped it: a host whose kernel or service manager refuses one
// of them, such as a unit whose mounts over /proc forbid a new proc, fails here, with the last line
// bubblewrap or the helper printed.
func (s *Sandbox) Check() error {
	var stderr bytes.Buffer
	code, err := s.run([]string{"true"}, &stderr, checkTimeout)
	switch {
	case err != nil:
		return err
	case code != 0 && strings.TrimSpace(stderr.String()) == "":
		// 128 and a signal's number where a signal ended it, such as 159 for a seccomp filter's SIGSYS.
		return fmt.Errorf("a sandbox running true exited %d and printed nothing", code)
	case code != 0:
		lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
		return fmt.Errorf("a sandbox running true exited %d: %s", code, lines[len(lines)-1])
	}

	return nil
}

// sandbox is the checked sandbox running argv: a private /tmp and /run, and the helper's run stage
// running argv in /tmp. It sends nothing out.
func (s *Sandbox) sandbox(argv []string) sandboxSpec {
	return sandboxSpec{
		hostname: checkHostname,
		home:     "/tmp",
		folders:  []string{"--tmpfs", "/tmp", "--tmpfs", "/run"},
		workdir:  "/tmp",
		stage:    []string{"run", "--workdir", "/tmp"},
		writable: []string{"/tmp"},
		argv:     argv,
	}
}
