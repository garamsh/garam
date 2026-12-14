package mvmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"time"
)

// pkexec's exit codes for a prompt the owner dismissed and for an
// authorisation it could not obtain (pkexec(1)), which come before any
// of mvmctl's own.
const (
	pkexecDismissed     = 126
	pkexecNotAuthorized = 127
)

// The exit codes of mvmctl setup single-host and the state its one line
// of JSON names with each (mvmd docs/operations/naru/set-up-a-single-host.md).
var setupStates = map[int]struct {
	answered string
	state    State
}{
	0: {"ready", StateReady},
	1: {"failed", StateFailed},
	3: {"no-kvm", StateNoKVM},
	4: {"host-unfit", StateHostUnfit},
}

// Runner runs a program.
type Runner interface {
	// Run runs name with args and answers what it wrote to standard
	// output and its exit code. err is set only where the program could
	// not be run to an exit code: exec.ErrNotFound for one that is not
	// on the PATH.
	Run(ctx context.Context, name string, args ...string) (stdout []byte, code int, err error)
}

// ExecRunner is the Runner of the system's programs.
type ExecRunner struct{}

// Run implements Runner.
func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, int, error) {
	out, err := exec.CommandContext(ctx, name, args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() >= 0 {
		return out, exit.ExitCode(), nil
	}
	if err != nil {
		return nil, -1, err
	}
	return out, 0, nil
}

// setupAnswer is mvmctl setup single-host's one line of JSON.
type setupAnswer struct {
	State       string    `json:"state"`
	MachineAPI  string    `json:"machineApi"`
	Certificate string    `json:"certificate"`
	Key         string    `json:"key"`
	CA          string    `json:"ca"`
	Proxy       string    `json:"proxy"`
	ProxyCA     string    `json:"proxyCa"`
	GatewayKey  string    `json:"gatewayKey"`
	NotAfter    time.Time `json:"notAfter"`
	Missing     []Missing `json:"missing"`
	Error       string    `json:"error"`
}

// setup runs mvmd's setup program mvmctl as root through pkexec for
// login, the user garam runs as, and reads what it came to at now.
func setup(ctx context.Context, runner Runner, mvmctl, login string, now time.Time) Host {
	out, code, err := runner.Run(ctx, "pkexec", mvmctl, "setup", "single-host", "--user", login)
	host := Host{At: now}
	switch {
	case errors.Is(err, exec.ErrNotFound):
		host.State = StateNoPkexec
		return host
	case err != nil:
		return failed(host, fmt.Sprintf("pkexec %s could not be run: %v", mvmctl, err))
	case code == pkexecDismissed || code == pkexecNotAuthorized:
		host.State = StateRefused
		return host
	}
	expected, known := setupStates[code]
	var answer setupAnswer
	if !known || json.Unmarshal(lastLine(out), &answer) != nil || answer.State != expected.answered {
		return failed(host, fmt.Sprintf("mvmctl setup single-host exited %d without the answer garam reads", code))
	}
	host.State = expected.state
	switch host.State {
	case StateReady:
		if u, err := url.Parse(answer.MachineAPI); err != nil || u.Scheme != "https" || u.Host == "" ||
			answer.Certificate == "" || answer.Key == "" || answer.CA == "" {
			return failed(host, "mvmctl setup single-host answered ready without the Machine API's URL and garam's caller files")
		}
		host.MachineAPI, host.Certificate, host.Key, host.CA = answer.MachineAPI, answer.Certificate, answer.Key, answer.CA
		host.Proxy, host.ProxyCA = answer.Proxy, answer.ProxyCA
		host.GatewayKey = answer.GatewayKey
		host.NotAfter = answer.NotAfter
	case StateNoKVM, StateHostUnfit:
		host.Missing = answer.Missing
	case StateFailed:
		host.Error = answer.Error
	}
	return host
}

// failed is host as a setup that failed for why.
func failed(host Host, why string) Host {
	host.State, host.Error = StateFailed, why
	return host
}

// lastLine is the last line of out that is not empty: mvmctl writes its
// answer as one line, and a line before it would not be its own.
func lastLine(out []byte) []byte {
	lines := bytes.Split(bytes.TrimSpace(out), []byte("\n"))
	return lines[len(lines)-1]
}
