package hostworkspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// maxAnswer bounds what is read of a folder command's answer and of what it says went wrong.
const maxAnswer = 32 << 20

// readyFolders makes the workspace's own folders and readies them, and its account's login folder,
// for one start: what configures the engine is taken out, and the way to the login laid anew. The
// function it answers is called once the run ended.
func (p *Provider) readyFolders(spec v1alpha1.Spec, l layout) (func(), error) {
	release := func() {}
	if err := l.makeOwnFolders(); err != nil {
		return release, err
	}
	if err := l.makeSharedMounts(); err != nil {
		return release, err
	}
	req, binds, err := p.readyRequest(spec, l)
	if err != nil {
		return release, err
	}
	login, err := p.namedLogin(spec)
	if err != nil {
		return release, err
	}
	if a := p.accountOf(harnessOf(spec), login); a != nil {
		if err := a.writeSettings(l.settings); err != nil {
			return release, err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), readyTimeout)
	defer cancel()
	if req.Login != nil {
		if release, err = p.useLogin(ctx, harnessOf(spec), spec.Labels[LabelAccount]); err != nil {
			return func() {}, err
		}
		p.mu.Lock()
		admit := p.admitLogin
		p.mu.Unlock()
		if admit != nil {
			// No sign-in changes the login from here until the workspace runs.
			if err := admit(harnessOf(spec), spec.Labels[LabelAccount], spec.Labels[LabelBotName]); err != nil {
				return release, err
			}
		}
	}
	_, err = p.prepare(ctx, binds, req)

	return release, err
}

// useLogin notes that something runs on the account until the function it answers is called. Where
// nothing did, all but the login file is first removed from its folder. The note is a lock of a file
// beside the folder, since the place's two providers share the logins, and a daemon that was killed
// holds none.
func (p *Provider) useLogin(ctx context.Context, harness, account string) (func(), error) {
	dir, err := p.accountFolder(harness, account)
	if err != nil {
		return nil, err
	}
	file, alone, err := lockLogin(ctx, dir, false)
	if err != nil {
		return nil, err
	}
	release := func() { _ = file.Close() }
	if !alone {
		return release, nil
	}
	if _, err := p.readyLoginFolder(ctx, *Profiles[harness].Account.kept(dir), dir, true); err != nil {
		release()
		return nil, err
	}
	// Another may hold it alone between the two locks: it then cleans the folder before this one runs.
	if err := flock(ctx, file, unix.LOCK_SH); err != nil {
		release()
		return nil, err
	}

	return release, nil
}

// loginLock is the file that is locked for the login folder dir. An account's id holds no dot, so the name
// is no account's.
func loginLock(dir string) string { return dir + ".used" }

// lockLogin locks the login folder dir for one that is alone on it, and unless alone is asked for,
// where others are on it, beside them. It answers whether it is alone.
func lockLogin(ctx context.Context, dir string, alone bool) (*os.File, bool, error) {
	file, err := os.OpenFile(loginLock(dir), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, false, err
	}
	if !alone {
		err = unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB) //nolint:gosec // a descriptor fits
		if err == nil {
			return file, true, nil
		}
		if errors.Is(err, unix.EWOULDBLOCK) {
			err = flock(ctx, file, unix.LOCK_SH)
		}
	} else {
		err = flock(ctx, file, unix.LOCK_EX)
	}
	if err != nil {
		_ = file.Close()
		return nil, false, fmt.Errorf("the login folder is in use: %w", err)
	}

	return file, alone, nil
}

// lockPoll is how often a lock another holds is asked for again.
const lockPoll = 20 * time.Millisecond

func flock(ctx context.Context, file *os.File, how int) error {
	for {
		err := unix.Flock(int(file.Fd()), how|unix.LOCK_NB) //nolint:gosec // a descriptor fits
		if !errors.Is(err, unix.EWOULDBLOCK) && !errors.Is(err, unix.EINTR) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(lockPoll):
		}
	}
}

// prepare runs the guest helper's prepare and logs what it could not remove.
func (p *Provider) prepare(ctx context.Context, binds []string, req guest.PrepareRequest) (guest.PrepareAnswer, error) {
	var answer guest.PrepareAnswer
	if err := p.folderCommand(ctx, "prepare", binds, req, &answer); err != nil {
		return guest.PrepareAnswer{}, err
	}
	if len(answer.Left) > 0 {
		p.log.Warn("what a workspace left could not be removed", "count", len(answer.Left), "first", answer.Left[0], "binds", binds)
	}

	return answer, nil
}

// checkFollowsNoLink refuses a place whose sandbox does not keep the kernel from following a link in a
// login folder, with ErrFollowsLinks. Found at a start alone, it would read as an engine's own exit.
func (p *Provider) checkFollowsNoLink() error {
	ctx, cancel := context.WithTimeout(context.Background(), readyTimeout)
	defer cancel()
	dir, err := os.MkdirTemp(p.cfg.RuntimeDir, "links-")
	if err != nil {
		return err
	}
	defer os.Remove(dir)
	spec := sandboxSpec{
		hostname: checkHostname,
		home:     "/tmp",
		folders:  []string{"--tmpfs", "/tmp", "--tmpfs", "/run"},
		workdir:  "/tmp",
		stage:    []string{"run", "--workdir", "/tmp"},
		writable: []string{"/tmp"},
		argv:     []string{"true"},
	}
	run := func(login string) error {
		spec.login = login
		stderr := &Bounded{Left: maxLine}
		code, err := p.bubblewrap.once(ctx, spec, streams{err: stderr})
		if err == nil && code != 0 {
			err = fmt.Errorf("exit %d: %s", code, strings.TrimSpace(stderr.String()))
		}

		return err
	}
	if err := run(""); err != nil {
		return fmt.Errorf("hostworkspace: the sandbox of a login: %w", err)
	}
	if err := run(dir); err != nil {
		return fmt.Errorf("%w: %w", ErrFollowsLinks, err)
	}

	return nil
}

// folderCommand runs one of the guest helper's folder commands in a sandbox that shows the folders of
// binds and no other, reaches no network, and writes in those folders alone.
func (p *Provider) folderCommand(ctx context.Context, name string, binds []string, request, answer any) error {
	return p.stepCommand(ctx, name, "", binds, request, answer)
}

// stepCommand is folderCommand, whose sandbox sends out through the egress proxy at the socket in
// egress, and nowhere where that is empty.
func (p *Provider) stepCommand(ctx context.Context, name, egress string, binds []string, request, answer any) error {
	raw, err := json.Marshal(request)
	if err != nil {
		return err
	}
	spec := sandboxSpec{
		hostname:  "folders",
		home:      "/tmp",
		egressDir: egress,
		folders:   append([]string{"--tmpfs", "/tmp", "--tmpfs", "/run"}, binds...),
		workdir:   "/tmp",
		stage:     []string{"run", "--workdir", "/tmp"},
		writable:  []string{"/tmp"},
		argv:      append(append([]string{guestHelperPath}, p.bubblewrap.helperArgs...), name),
	}
	if dir := p.folderPrograms; dir != "" {
		spec.folders = append(spec.folders, "--ro-bind", dir, dir)
		spec.env = []map[string]string{{"PATH": dir + ":" + workspacePath}}
	}
	for i := 0; i+2 < len(binds); i += 3 {
		if binds[i] == "--bind" {
			spec.writable = append(spec.writable, binds[i+2])
		}
	}
	out, stderr := &Bounded{Left: maxAnswer}, &Bounded{Left: maxLine}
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

// LoginFile readies the login folder of an account and answers the state of its login file: whether
// it is there, and what differs once anything wrote or replaced it. The file is not opened.
func (p *Provider) LoginFile(ctx context.Context, harness, account string) (LoginFile, error) {
	dir, err := p.accountFolder(harness, account)
	if err != nil {
		return LoginFile{}, err
	}

	return p.readyLoginFolder(ctx, *Profiles[harness].Account.kept(dir), dir, false)
}

// readyLoginFolder cleans a login folder, of all but the login file where unused says that nothing
// runs on it.
func (p *Provider) readyLoginFolder(ctx context.Context, account AccountLogin, dir string, unused bool) (LoginFile, error) {
	ctx, cancel := context.WithTimeout(ctx, readyTimeout)
	defer cancel()
	req := guest.PrepareRequest{Login: account.folder(readyLogin)}
	req.Login.Unused = unused
	answer, err := p.prepare(ctx, []string{"--bind", dir, readyLogin}, req)
	if err != nil {
		return LoginFile{}, err
	}

	return answer.Login, nil
}

// RunEngine runs the command in a sandbox built as a workspace's is and answers its exit code. The
// sandbox shows the account's login folder, readied first, and an engine folder and HOME made for the
// run and gone with it, so nothing a Bot wrote configures the engine; it reaches the engine's own
// hosts alone. The end of ctx ends it.
func (p *Provider) RunEngine(ctx context.Context, c EngineCommand) (int, error) {
	dir, err := p.accountFolder(c.Harness, c.Account)
	if err != nil {
		return 0, err
	}
	account := p.accounts.of(c.Harness + "/" + c.Account)
	account.RLock()
	defer account.RUnlock()
	if err := ctx.Err(); err != nil {
		// A sign-in held the account, and its login is not the one the caller asks of.
		return 0, err
	}
	release, err := p.useLogin(ctx, c.Harness, c.Account)
	if err != nil {
		return 0, err
	}
	defer release()
	if _, err := p.LoginFile(ctx, c.Harness, c.Account); err != nil {
		return 0, err
	}

	return p.runEngineOn(ctx, c, *p.accountOf(c.Harness, dir), dir, false, Profiles[c.Harness].Hosts)
}

// TryLogin runs the command as RunEngine does, on a folder made for the run and gone with it in place
// of an account's: its login file holds login, and there is none where that is nil. The engine reaches
// no address, so that a login made up to see what the engine does with it goes to no provider.
func (p *Provider) TryLogin(ctx context.Context, c EngineCommand, login []byte) (int, error) {
	account := Profiles[c.Harness].Account
	if account == nil {
		return 0, fmt.Errorf("the engine %q keeps no login folder of an account", c.Harness)
	}
	dir, err := os.MkdirTemp(p.cfg.RuntimeDir, "login-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(dir)
	if err := os.MkdirAll(filepath.Join(dir, account.Folder), 0o700); err != nil {
		return 0, err
	}
	if login != nil {
		if err := os.WriteFile(filepath.Join(dir, account.Folder, account.File), login, 0o600); err != nil {
			return 0, err
		}
	}

	return p.runEngineOn(ctx, c, *p.accountOf(c.Harness, ""), dir, true, nil)
}

// signInGrace is how long a workspace gets to end its work when its account was signed in anew.
const signInGrace = 10 * time.Second

// SignIn runs the engine's own sign-in, as RunEngine runs a command, in a login folder made for it,
// which no Bot has seen. Where it exits 0 and left a login before ctx ended, the workspaces of the account are
// stopped, and once each has ended that folder takes the account's place whole, so that each next
// start is on the new login; otherwise, and where one does not end, the account's folder is as it was.
// It answers the exit code. others are the place's other providers, whose workspaces of the account are
// stopped too, and only then: a sign-in takes the person minutes and may fail.
func (p *Provider) SignIn(ctx context.Context, c EngineCommand, others ...*Provider) (int, error) {
	if Profiles[c.Harness].Account == nil || !accountID.MatchString(c.Account) {
		return 0, fmt.Errorf("the place keeps no login folder %q for %s", c.Account, c.Harness)
	}
	login, err := p.accountOf(c.Harness, "").signedInAs(c)
	if err != nil {
		return 0, err
	}
	accounts := filepath.Join(p.cfg.Logins, c.Harness)
	if err := os.MkdirAll(accounts, 0o700); err != nil {
		return 0, err
	}
	// What a sign-in that was killed left. Nobody signs in to one account twice at once.
	old, err := filepath.Glob(filepath.Join(accounts, c.Account+signInSuffix+"*"))
	if err != nil {
		return 0, err
	}
	for _, dir := range old {
		p.discard(ctx, dir)
	}
	fresh, err := os.MkdirTemp(accounts, c.Account+signInSuffix)
	if err != nil {
		return 0, err
	}
	// The end of ctx does not keep the old login on the disk.
	defer p.discard(context.WithoutCancel(ctx), fresh)
	if err := os.MkdirAll(filepath.Join(fresh, login.Folder), 0o700); err != nil {
		return 0, err
	}
	code, err := p.runEngineOn(ctx, c, *login, fresh, true, Profiles[c.Harness].Hosts)
	if err != nil || code != 0 {
		return code, err
	}
	state, err := p.readyLoginFolder(ctx, *login, fresh, true)
	if err != nil {
		return 0, err
	}
	if !state.Present {
		return 0, fmt.Errorf("the %s sign-in ended and left no login", c.Harness)
	}
	if c.Left != nil {
		c.Left()
	}
	// No workspace of the account starts between the stop and the change.
	providers := append([]*Provider{p}, others...)
	for _, each := range providers {
		account := each.accounts.of(c.Harness + "/" + c.Account)
		account.Lock()
		defer account.Unlock()
	}
	// The wait for them may outlast the person's: nothing is stopped for a sign-in that was ended.
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	for _, each := range providers {
		if err := each.StopAccount(ctx, c.Harness, c.Account, signInGrace); err != nil {
			return 0, err
		}
	}
	// A provider the caller did not name may run one.
	wait, cancel := context.WithTimeout(ctx, signInGrace)
	defer cancel()
	used, _, err := lockLogin(wait, filepath.Join(accounts, c.Account), true)
	if err != nil {
		return 0, err
	}
	defer used.Close()

	put := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}

		return takePlace(fresh, filepath.Join(accounts, c.Account))
	}
	if c.Place != nil {
		return 0, c.Place(put)
	}

	return 0, put()
}

// signInSuffix is in the name of the folder a sign-in runs in, after the account's id, which holds no
// dot, and before what makes it one of its own.
const signInSuffix = ".signin-"

// DropSignIns removes the folders that sign-ins that were killed left, of accounts that held does not
// know. It is called while no sign-in runs.
func (p *Provider) DropSignIns(ctx context.Context, harness string, held func(account string) bool) error {
	accounts := filepath.Join(p.cfg.Logins, harness)
	entries, err := os.ReadDir(accounts)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, e := range entries {
		if account, _, ok := strings.Cut(e.Name(), signInSuffix); ok && e.IsDir() && accountID.MatchString(account) && !held(account) {
			p.discard(ctx, filepath.Join(accounts, e.Name()))
		}
	}

	return nil
}

// discard removes the folder of a sign-in or the login folder one took the place of. A Bot may have
// written in it, so it is emptied in a sandbox. One that stays is logged, and tried again at the
// account's next sign-in; it is in no workspace's way.
func (p *Provider) discard(ctx context.Context, dir string) {
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, readyTimeout)
	defer cancel()
	_, err := p.prepare(ctx, []string{"--bind", dir, readyLogin}, guest.PrepareRequest{Empty: readyLogin})
	if err := errors.Join(err, os.Remove(dir)); err != nil {
		p.log.Warn("an old login folder could not be removed", "folder", dir, "error", err)
	}
}

// takePlace puts the folder fresh at place in one step, leaving what was there at fresh.
func takePlace(fresh, place string) error {
	if _, err := os.Lstat(place); errors.Is(err, fs.ErrNotExist) {
		return os.Rename(fresh, place)
	}

	return unix.Renameat2(unix.AT_FDCWD, fresh, unix.AT_FDCWD, place, unix.RENAME_EXCHANGE)
}

// StopAccount stops every workspace that runs on the account and answers once each has ended, so none
// starts again by itself: the next start of each is its caller's. It answers an error where one did
// not end.
func (p *Provider) StopAccount(ctx context.Context, harness, account string, grace time.Duration) error {
	all, err := p.List(ctx)
	if err != nil {
		return err
	}
	var stopped []v1alpha1.Name
	for _, ws := range all {
		if harnessOf(ws.Spec) != harness || ws.Spec.Labels[LabelAccount] != account {
			continue
		}
		p.loginStops(ws.Name, ws.Spec.Labels[LabelBotName])
		// The login is another's or is replaced, so no renewal of it is waited for.
		if _, err := p.stop(ws.Name, grace, false); err != nil && !errors.Is(err, v1alpha1.ErrNotFound) {
			return err
		}
		stopped = append(stopped, ws.Name)
	}
	// Past its grace and the helper's margins a workspace is killed.
	ctx, cancel := context.WithTimeout(ctx, grace+3*stopMargin)
	defer cancel()
	for _, name := range stopped {
		p.mu.Lock()
		proc := p.live[name]
		p.mu.Unlock()
		if proc == nil {
			continue
		}
		select {
		case <-proc.done:
		case <-ctx.Done():
			return fmt.Errorf("the workspace %s did not end: %w", name, ctx.Err())
		}
	}

	return nil
}

// runEngineOn runs the command on the login folder dir, whose login the engine keeps as account and which no
// Bot has seen where fresh, and lets it reach hosts alone.
func (p *Provider) runEngineOn(ctx context.Context, c EngineCommand, account AccountLogin, dir string, fresh bool, hosts []string) (int, error) {
	scratch, err := os.MkdirTemp(p.cfg.RuntimeDir, "engine-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(scratch)
	spec, err := p.engineSandbox(c, account, dir, scratch, fresh)
	if err != nil {
		return 0, err
	}
	if c.Loopback != 0 {
		listener, err := loopbackListener(filepath.Join(scratch, loopbackSocketName))
		if err != nil {
			return 0, fmt.Errorf("the way to the engine's port: %w", err)
		}
		defer listener.Close()
		spec.inherit = []*os.File{listener}
		spec.stage = append(spec.stage, "--callback-port", strconv.Itoa(c.Loopback))
		c.Reach(func(ctx context.Context) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", filepath.Join(scratch, loopbackSocketName))
		})
	}
	renewing := p.renewing(account, "", dir)
	rules := egressRules{login: hosts, renewing: renewing}
	egress, err := startEgress(filepath.Join(spec.egressDir, egressSocketName), rules, p.log.With("engine", c.Harness), p.network)
	if err != nil {
		return 0, fmt.Errorf("the egress proxy: %w", err)
	}
	defer egress.close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if c.Enough != nil {
		go func() {
			defer cancel()
			select {
			case <-c.Enough:
			case <-ctx.Done():
				return
			}
			limit, stop := context.WithTimeout(ctx, EnoughWaits)
			defer stop()
			_ = p.renewals.wait(limit, func(r *renewal) bool { return r.workspace == "" && r.file == renewing.file })
		}()
	}

	return p.bubblewrap.once(ctx, spec, streams{in: c.Stdin, out: c.Stdout, err: c.Stderr})
}

// loopbackSocketName is the socket, in an engine command's own folder, by which its port is reached.
const loopbackSocketName = "c"

// loopbackListener is the listening socket at path a sandbox's helper inherits.
func loopbackListener(path string) (*os.File, error) {
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	listener.SetUnlinkOnClose(false)
	defer listener.Close()

	return listener.File()
}

// engineSandbox is the sandbox of one engine command on the login folder dir, its egress socket and
// settings below scratch.
func (p *Provider) engineSandbox(c EngineCommand, account AccountLogin, dir, scratch string, signIn bool) (sandboxSpec, error) {
	profile := Profiles[c.Harness]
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
	if signIn {
		// No Bot has seen this folder, and an engine may follow links of its own in it.
		s.binds = append(s.binds, "--bind", dir, loginMount)
	} else {
		s.login = dir
		s.binds = append(s.binds, account.beside(settings)...)
	}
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
	if c.Harness == ClaudeHarness {
		s.env = append(s.env, p.claudeStatisticsOff())
	}
	program := []string{c.Harness}
	if e := p.engine(spec); e != nil && len(e.Command) > 0 {
		program = e.Command
	}
	if c.Harness == CodexHarness && p.cfg.Fetched == nil && (p.engine(spec) == nil || len(p.engine(spec).Command) == 0) {
		if file := p.outOfView("codex", false); file != "" {
			s.binds = append(s.binds, "--ro-bind", file, file)
			program = []string{file}
		}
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
	// The fetched programs are the only ones a place that fetches engines runs.
	fetched, err := p.fetchedMount(&s, c.Harness)
	if err != nil {
		return sandboxSpec{}, err
	}
	if file := fetched[c.Harness]; file != "" {
		program = []string{file}
	}
	if c.Adapter {
		program = p.entrypoint(spec)
	}
	s.argv = append(append([]string{}, program...), c.Args...)
	if c.Adapter {
		p.adapterMount(&s)
	}
	if c.Script != "" {
		s.argv = append([]string{"/bin/sh", "-c", c.Script}, s.argv...)
	}

	return s, nil
}
