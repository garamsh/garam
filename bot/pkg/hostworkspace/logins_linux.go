package hostworkspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// maxAnswer bounds what is read of a folder command's answer and of what it says went wrong.
const maxAnswer = 32 << 20

// readyFolders makes the workspace's own folders and readies them, and its account's login folder,
// for one start: what configures the engine is taken out, and the way to the login laid anew.
func (p *Provider) readyFolders(spec v1alpha1.Spec, l layout) error {
	if err := l.makeOwnFolders(); err != nil {
		return err
	}
	req, binds, err := p.readyRequest(spec, l)
	if err != nil {
		return err
	}
	if a := profileOf(spec).Account; a != nil {
		if err := a.writeSettings(l.settings); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), readyTimeout)
	defer cancel()
	var answer guest.PrepareAnswer

	return p.folderCommand(ctx, "prepare", binds, req, &answer)
}

// folderCommand runs one of the guest helper's folder commands in a sandbox that shows the folders of
// binds and no other, reaches no network, and writes in those folders alone.
func (p *Provider) folderCommand(ctx context.Context, name string, binds []string, request, answer any) error {
	raw, err := json.Marshal(request)
	if err != nil {
		return err
	}
	spec := sandboxSpec{
		hostname: "folders",
		home:     "/tmp",
		folders:  append([]string{"--tmpfs", "/tmp", "--tmpfs", "/run"}, binds...),
		workdir:  "/tmp",
		stage:    []string{"run", "--workdir", "/tmp"},
		writable: []string{"/tmp"},
		argv:     append(append([]string{guestHelperPath}, p.bubblewrap.helperArgs...), name),
	}
	for i := 0; i+2 < len(binds); i += 3 {
		if binds[i] == "--bind" {
			spec.writable = append(spec.writable, binds[i+2])
		}
	}
	out, stderr := &bounded{left: maxAnswer}, &bounded{left: maxLine}
	code, err := p.bubblewrap.once(ctx, spec, streams{in: bytes.NewReader(raw), out: out, err: stderr})
	if err != nil {
		return fmt.Errorf("ready the folders: %w", err)
	}
	if code != 0 {
		return fmt.Errorf("ready the folders: exit %d: %s", code, strings.TrimSpace(stderr.String()))
	}
	if err := json.Unmarshal(out.Bytes(), answer); err != nil {
		return fmt.Errorf("ready the folders: the answer: %w", err)
	}

	return nil
}

// maxLine bounds what is kept of a command's own words about its failure.
const maxLine = 4 << 10

// bounded keeps the first bytes written to it and drops the rest.
type bounded struct {
	bytes.Buffer
	left int
}

func (b *bounded) Write(p []byte) (int, error) {
	n := min(b.left, len(p))
	b.left -= n
	b.Buffer.Write(p[:n])

	return len(p), nil
}

// LoginFile readies the login folder of an account and answers the state of its login file: whether
// it is there, and what differs once anything wrote or replaced it. The file is not opened.
func (p *Provider) LoginFile(ctx context.Context, harness, account string) (LoginFile, error) {
	dir, err := p.accountFolder(harness, account)
	if err != nil {
		return LoginFile{}, err
	}

	return p.readyLoginFolder(ctx, harness, dir)
}

func (p *Provider) readyLoginFolder(ctx context.Context, harness, dir string) (LoginFile, error) {
	ctx, cancel := context.WithTimeout(ctx, readyTimeout)
	defer cancel()
	var answer guest.PrepareAnswer
	req := guest.PrepareRequest{Login: Profiles[harness].Account.folder(readyLogin)}
	if err := p.folderCommand(ctx, "prepare", []string{"--bind", dir, readyLogin}, req, &answer); err != nil {
		return LoginFile{}, err
	}

	return answer.Login, nil
}

// RunEngine runs the command in a sandbox built as a workspace's is and answers its exit code. The
// sandbox shows the account's login folder, readied first, and an engine folder and HOME made for the
// run and gone with it, so nothing a Bot wrote configures the engine; it reaches the engine's own
// hosts alone. The end of ctx ends it.
func (p *Provider) RunEngine(ctx context.Context, c EngineCommand) (int, error) {
	if _, err := p.LoginFile(ctx, c.Harness, c.Account); err != nil {
		return 0, err
	}
	dir, err := p.accountFolder(c.Harness, c.Account)
	if err != nil {
		return 0, err
	}

	return p.runEngineOn(ctx, c, dir, false)
}

// signInGrace is how long a workspace gets to end its work when its account was signed in anew.
const signInGrace = 10 * time.Second

// SignIn runs the engine's own sign-in, as RunEngine runs a command, in a login folder made for it,
// which no Bot has seen. Where it exits 0 and left a login, that folder takes the account's place
// whole and the workspaces of the account are stopped, so that each next start is on the new login;
// otherwise the account's folder is as it was. It answers the exit code.
func (p *Provider) SignIn(ctx context.Context, c EngineCommand) (int, error) {
	if Profiles[c.Harness].Account == nil || !accountID.MatchString(c.Account) {
		return 0, fmt.Errorf("the place keeps no login folder %q for %s", c.Account, c.Harness)
	}
	accounts := filepath.Join(p.cfg.Logins, c.Harness)
	if err := os.MkdirAll(accounts, 0o700); err != nil {
		return 0, err
	}
	fresh := filepath.Join(accounts, c.Account+signInSuffix)
	// A sign-in that was killed left it. Nobody signs in to one account twice at once.
	if err := errors.Join(os.RemoveAll(fresh), os.MkdirAll(filepath.Join(fresh, Profiles[c.Harness].Account.Folder), 0o700)); err != nil {
		return 0, err
	}
	defer os.RemoveAll(fresh)
	code, err := p.runEngineOn(ctx, c, fresh, true)
	if err != nil || code != 0 {
		return code, err
	}
	state, err := p.readyLoginFolder(ctx, c.Harness, fresh)
	if err != nil {
		return 0, err
	}
	if !state.Present {
		return 0, fmt.Errorf("the %s sign-in ended and left no login", c.Harness)
	}
	if err := takePlace(fresh, filepath.Join(accounts, c.Account)); err != nil {
		return 0, err
	}

	return 0, p.StopAccount(ctx, c.Harness, c.Account, signInGrace)
}

// signInSuffix ends the name of the folder a sign-in runs in. No account's id holds a dot.
const signInSuffix = ".signin"

// takePlace puts the folder fresh at place in one step, leaving what was there at fresh.
func takePlace(fresh, place string) error {
	if _, err := os.Lstat(place); errors.Is(err, fs.ErrNotExist) {
		return os.Rename(fresh, place)
	}

	return unix.Renameat2(unix.AT_FDCWD, fresh, unix.AT_FDCWD, place, unix.RENAME_EXCHANGE)
}

// StopAccount stops every workspace that runs on the account, so none starts again by itself: the
// next start of each is its caller's.
func (p *Provider) StopAccount(ctx context.Context, harness, account string, grace time.Duration) error {
	all, err := p.List(ctx)
	if err != nil {
		return err
	}
	for _, ws := range all {
		if harnessOf(ws.Spec) != harness || ws.Spec.Labels[LabelAccount] != account {
			continue
		}
		if _, err := p.Stop(ctx, ws.Name, grace); err != nil && !errors.Is(err, v1alpha1.ErrNotFound) {
			return err
		}
	}

	return nil
}

func (p *Provider) runEngineOn(ctx context.Context, c EngineCommand, dir string, signIn bool) (int, error) {
	scratch, err := os.MkdirTemp(p.cfg.RuntimeDir, "engine-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(scratch)
	spec, err := p.engineSandbox(c, dir, scratch, signIn)
	if err != nil {
		return 0, err
	}
	rules := egressRules{login: Profiles[c.Harness].Hosts}
	egress, err := startEgress(filepath.Join(spec.egressDir, egressSocketName), rules, p.log.With("engine", c.Harness), p.network)
	if err != nil {
		return 0, fmt.Errorf("the egress proxy: %w", err)
	}
	defer egress.close()

	return p.bubblewrap.once(ctx, spec, streams{in: c.Stdin, out: c.Stdout, err: c.Stderr})
}

// engineSandbox is the sandbox of one engine command on the login folder dir, its egress socket and
// settings below scratch.
func (p *Provider) engineSandbox(c EngineCommand, dir, scratch string, signIn bool) (sandboxSpec, error) {
	profile := Profiles[c.Harness]
	account := *profile.Account
	target := filepath.Join(homePath, profile.Login)
	settings, egress := filepath.Join(scratch, "settings"), filepath.Join(scratch, "e")
	if err := errors.Join(account.writeSettings(settings), os.Mkdir(egress, 0o700)); err != nil {
		return sandboxSpec{}, err
	}
	labels := map[string]string{}
	if c.Harness != ClaudeHarness {
		labels[HarnessLabel] = c.Harness
	}
	spec := v1alpha1.Spec{Labels: labels}
	s := sandboxSpec{
		hostname:  "engine",
		home:      homePath,
		egressDir: egress,
		folders:   []string{"--tmpfs", v1alpha1.DataPath, "--tmpfs", "/tmp", "--tmpfs", "/run", "--dir", homePath, "--dir", target},
		workdir:   v1alpha1.DataPath,
		stage:     []string{"run"},
		writable:  []string{v1alpha1.DataPath, "/tmp", loginMount},
	}
	for _, path := range p.cfg.ReadOnly {
		s.binds = append(s.binds, "--ro-bind", path, path)
	}
	s.binds = append(s.binds, "--bind", dir, loginMount)
	switch {
	case account.Variable != "":
		s.binds = append(s.binds, account.settings(settings, target)...)
	case signIn:
		// The engine's configuration folder is the login folder itself, which is fresh.
		account.Variable = account.SignInVariable
		s.binds = append(s.binds, account.settings(settings, filepath.Join(loginMount, account.Folder))...)
	default:
		s.binds = append(s.binds, account.settings(settings, target)...)
		s.binds = append(s.binds, "--symlink", filepath.Join(loginMount, account.Folder, account.File), filepath.Join(target, account.File))
	}
	s.env = []map[string]string{p.cfg.Env, c.Env, account.environment()}
	program := []string{c.Harness}
	if e := p.engine(spec); e != nil && len(e.Command) > 0 {
		program = e.Command
	}
	if c.Harness == ClaudeHarness {
		if err := p.claudeCommand(&s, spec); err != nil {
			return sandboxSpec{}, err
		}
		program = []string{"claude"}
		if own := s.environment()[claudeCommandVariable]; own != "" {
			program = []string{own}
		}
	}
	s.argv = append(append([]string{}, program...), c.Args...)

	return s, nil
}
