// Package opencode asks the opencode installed on this PC which models
// it can run with no key and no login.
package opencode

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/engine"
	"github.com/garamsh/garam/lib/errorx"
)

// questions are how opencode is asked for its models: as release 2
// takes it, whose question would otherwise start its background service,
// and as release 1 does.
var questions = [][]string{
	{"models", "--standalone"},
	{"models", "opencode", "--refresh"},
}

// passed are the variables opencode is given of the app's: where
// programs are, and how the network is reached. None is a key.
var passed = []string{
	"PATH", "TMPDIR", "LANG", "SSL_CERT_FILE", "SSL_CERT_DIR", "NODE_EXTRA_CA_CERTS",
	"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "all_proxy", "no_proxy",
}

// errNone is an opencode that lists no model without a key.
var errNone = errorx.New(errorx.KindUnavailable, "opencode names no model that needs no key")

// own is a line that names a model of opencode's makers.
var own = regexp.MustCompile(`^opencode/[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Models is the engine.KeylessModels of the opencode a bot runs.
type Models struct {
	// Program answers that opencode's file, empty where there is none.
	Program func() string
}

var _ engine.KeylessModels = Models{}

// List implements engine.KeylessModels. opencode runs in an empty home
// of its own, so it finds neither the person's login nor their settings,
// as a bot's does not, and lists the models that need none.
func (m Models) List(ctx context.Context) (ids []string, err error) {
	program := m.Program()
	if program == "" {
		return nil, errNone
	}
	home, err := os.MkdirTemp("", "garam-opencode-")
	if err != nil {
		return nil, errorx.Wrap(err, "make opencode a home")
	}
	defer func() { err = errors.Join(err, os.RemoveAll(home)) }()
	var refused error
	for _, question := range questions {
		out, err := ask(ctx, program, home, question)
		if err != nil {
			refused = errors.Join(refused, errorx.Wrap(err, "opencode "+strings.Join(question, " ")))
			continue
		}
		for line := range strings.Lines(out) {
			if id := strings.TrimSpace(line); own.MatchString(id) && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			return ids, nil
		}
	}
	return nil, errors.Join(errNone, refused)
}

func ask(ctx context.Context, program, home string, question []string) (string, error) {
	cmd := exec.CommandContext(ctx, program, question...) //nolint:gosec // the caller names the program, and the questions are this package's
	cmd.Dir = home
	cmd.Env = []string{"HOME=" + home}
	for _, name := range passed {
		if value, ok := os.LookupEnv(name); ok {
			cmd.Env = append(cmd.Env, name+"="+value)
		}
	}
	for name, folder := range map[string]string{
		"XDG_CONFIG_HOME": "config", "XDG_DATA_HOME": "data", "XDG_CACHE_HOME": "cache", "XDG_STATE_HOME": "state", "XDG_RUNTIME_DIR": "run",
	} {
		cmd.Env = append(cmd.Env, name+"="+filepath.Join(home, folder))
	}
	out := &answer{}
	cmd.Stdout = out
	defer endWhole(cmd)()
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	// It ended well, and something it started holds its output still.
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	return out.String(), err
}

// maxAnswer bounds what is read of opencode's answer.
const maxAnswer = 1 << 20

var errLong = errorx.New(errorx.KindResourceExhausted, "opencode's answer is too long")

// answer is opencode's output, which refuses what is past maxAnswer.
type answer struct{ strings.Builder }

func (a *answer) Write(p []byte) (int, error) {
	if a.Len()+len(p) > maxAnswer {
		return 0, errLong
	}
	return a.Builder.Write(p)
}
