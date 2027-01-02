package hostworkspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/loginrenewal"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// The paths of a login and of the folders readied for a start, inside a sandbox.
const (
	// loginMount is where the login folder of the workspace's account is, read-write.
	loginMount = "/run/garam-login"
	// readyHome, readyEngine and readyLogin are where the sandbox that readies a workspace's folders
	// shows them.
	readyHome   = "/folders/home"
	readyEngine = "/folders/engine"
	readyLogin  = "/folders/login"
)

// readyTimeout bounds readying a workspace's folders, which takes far less unless a Bot filled one.
const readyTimeout = 30 * time.Second

// accountID is the grammar of an account's id, which names its folder.
var accountID = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,62}[a-z0-9])?$`)

// ValidAccount reports whether id may name an account's login folder.
func ValidAccount(id string) bool { return accountID.MatchString(id) }

// LoginFile is the state of an account's login file, told apart without opening it.
type LoginFile = guest.LoginFile

// Record is a record an engine kept of a workspace's runs in one working folder.
type Record = guest.Record

// ErrFollowsLinks is a host where a sandbox cannot be kept from following a link in a login folder, so
// that a place there has none (Config.Logins): its kernel is older than Linux 5.10, or its bubblewrap
// or a security module does not keep the mount's flag.
var ErrFollowsLinks = errors.New("this PC cannot keep a workspace from following links in a login folder, which takes Linux 5.10 or later")

// ErrNoLogin is an account with no login folder: the person has not signed in to it here.
var ErrNoLogin = errors.New("the account has no login folder in the place")

// ErrRuns is a workspace whose process has not ended, to which no records are copied.
var ErrRuns = errors.New("the workspace runs, and its engine's records are not copied then")

// RecordWorkdir is how a Record of the engine names the working folder dir. Two folders may have one
// name.
func RecordWorkdir(harness, dir string) string {
	if Profiles[harness].Records == guest.RecordsByFolder {
		return guest.FolderName(dir)
	}

	return dir
}

// EnoughWaits is how long a command goes on at most after EngineCommand.Enough: no engine waits longer for the
// answer to one renewal (AccountLogin.RenewsWithin) and writes it down.
const EnoughWaits = 55 * time.Second

// EngineCommand is one run of an engine's own command on the login of an account: its sign-in (SignIn)
// or its question of who is signed in (RunEngine).
type EngineCommand struct {
	// Harness and Account name the login.
	Harness, Account string
	// Args follow the engine's program: the person's claude or the system's, or Engine.Command.
	Args []string
	// Adapter has the engine's adapter, as a workspace starts it, run in the program's place with Args.
	Adapter bool
	// Script, where not empty, is run by the sandbox's sh in the program's place, which it finds as $0 and
	// Args as its own. What it leaves running ends with it.
	Script string
	// Console is a sign-in to the other kind of login (AccountLogin.Console).
	Console bool
	// Env is added to its environment.
	Env map[string]string
	// Stdin is what the command reads, nothing where nil. A reader that waits for the person is an
	// *os.File, which the command holds itself.
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	// Loopback is a port the command listens at on its sandbox's own loopback, zero for none. Reach is
	// handed the way to it before the command starts, for as long as the command runs. Nothing else of
	// that loopback is reached, and nothing of the host's is opened here.
	Loopback int
	Reach    func(dial func(context.Context) (net.Conn, error))
	// Enough, once closed, ends the command as soon as it is not renewing its login, or EnoughWaits after.
	Enough <-chan struct{}
	// Left is called by SignIn alone, once the engine ended and left a login, which then waits for what
	// goes on on the account's: a command that may be renewing it, and its workspaces' end.
	Left func()
	// Place is called by SignIn alone, once the new login may have the account's place: it calls put,
	// which gives it the place, or answers why it may not have it. Nil calls put.
	Place func(put func() error) error
}

// AdmitLogins has admit asked before each start of a workspace on an account's login, once no sign-in
// can change the login until the workspace runs: its error is why the workspace does not start.
func (p *Provider) AdmitLogins(admit func(harness, account, bot string) error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.admitLogin = admit
}

// AdmitConfined has admit asked before each start of a workspace whose Bot is confined (LabelConfined), with
// the file its Claude Code runs from: its error is why the workspace does not start. None starts where it
// was not called. admit is quick and calls nothing of the provider.
func (p *Provider) AdmitConfined(admit func(file string) error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.admitConfined = admit
}

// confinable answers why the workspace of spec, whose sandbox is s, may not start for its Bot is confined.
// p.mu is held.
func (p *Provider) confinable(spec v1alpha1.Spec, s sandboxSpec) error {
	if spec.Labels[LabelConfined] == "" {
		return nil
	}
	if p.admitConfined == nil || s.unsandboxed || harnessOf(spec) != ClaudeHarness || p.engine(spec) != nil {
		return errors.New("this place cannot keep a bot confined")
	}
	file := s.environment()[claudeCommandVariable]
	if fetched := s.programs["claude"]; fetched != "" {
		file = fetched
	}
	if file == "" {
		file = p.onCommandPath("claude")
	}
	file, err := filepath.EvalSymlinks(file)
	if err != nil {
		return err
	}

	return p.admitConfined(file)
}

// Bounded keeps the first Left bytes written to it and drops the rest. It holds its buffer in a field, since
// io.Copy and io.WriteString write past Write to what has a bytes.Buffer's own methods.
type Bounded struct {
	kept bytes.Buffer
	Left int
}

// Bytes is what was kept.
func (b *Bounded) Bytes() []byte { return b.kept.Bytes() }

func (b *Bounded) String() string { return b.kept.String() }

func (b *Bounded) Write(p []byte) (int, error) {
	n := min(b.Left, len(p))
	b.Left -= n
	b.kept.Write(p[:n])

	return len(p), nil
}

// harnessOf is the harness the spec names, claude-code where it names none.
func harnessOf(spec v1alpha1.Spec) string {
	if harness := spec.Labels[HarnessLabel]; harness != "" {
		return harness
	}

	return ClaudeHarness
}

// accountFolder is the login folder of an engine's account, whose parents no Bot writes in. An
// account the place does not keep is refused rather than another's bound.
func (p *Provider) accountFolder(harness, account string) (string, error) {
	if Profiles[harness].Account == nil {
		return "", fmt.Errorf("the engine %q keeps no login folder of an account", harness)
	}
	if !accountID.MatchString(account) {
		return "", fmt.Errorf("the account %q is not one this place keeps", account)
	}
	dir := filepath.Join(p.cfg.Logins, harness, account)
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return "", fmt.Errorf("%w: %s of %s", ErrNoLogin, account, harness)
	}

	return dir, nil
}

// namedLogin is the host folder of the login the spec's LabelAccount label names, empty where it
// names none or the place keeps none (bot ADR 0109). An engine with no account folders has none to name.
// The own login of a Bot is refused to every run but that Bot's unisolated one (garam ADR-0451 decision 9).
func (p *Provider) namedLogin(spec v1alpha1.Spec) (string, error) {
	account := spec.Labels[LabelAccount]
	if account == "" || p.cfg.Logins == "" {
		return "", nil
	}

	if p.ownerOf(harnessOf(spec), account) != "" && !p.opened(spec) {
		return "", errOwnLogin
	}

	return p.accountFolder(harnessOf(spec), account)
}

// makeOwnFolders makes the workspace's HOME and engine folder, beside its data and so where the
// workspace cannot rename them. A HOME kept in the data before is moved once, by its name alone; one
// the workspace put something else in place of is set aside and begun anew. The workspace does not
// run.
func (l layout) makeOwnFolders() error {
	inData := filepath.Join(l.data, filepath.Base(homePath))
	if _, err := os.Lstat(l.home); errors.Is(err, fs.ErrNotExist) {
		if err := os.Rename(inData, l.home); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if info, err := os.Lstat(l.home); err == nil && !info.IsDir() {
		if err := os.Rename(l.home, fmt.Sprintf("%s.kept-%d", l.home, time.Now().UnixNano())); err != nil {
			return err
		}
	}
	// The mount point of the HOME: bubblewrap would follow a link there.
	if info, err := os.Lstat(inData); err == nil && !info.IsDir() {
		if err := os.Remove(inData); err != nil {
			return err
		}
	}
	for _, dir := range []string{l.home, l.engine} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}

	return nil
}

// readyRequest is what a start of a workspace of spec asks of its folders, and the binds that show
// them: its HOME, its engine folder where that is its own, and its account's login folder.
func (p *Provider) readyRequest(spec v1alpha1.Spec, l layout) (guest.PrepareRequest, []string, error) {
	profile := profileOf(spec)
	login, err := p.namedLogin(spec)
	if err != nil {
		return guest.PrepareRequest{}, nil, err
	}
	req := guest.PrepareRequest{Home: readyHome}
	binds := []string{"--bind", l.home, readyHome}
	for folder := profile.Login; folder != "." && folder != ""; folder = filepath.Dir(folder) {
		req.HomeFolders = slices.Insert(req.HomeFolders, 0, folder)
	}
	if profile.Login == "" {
		return req, binds, nil
	}
	req.Engine = readyEngine
	for _, entry := range slices.Concat(profile.Config, profile.OwnConfig, profile.Cleared) {
		req.Remove = append(req.Remove, filepath.Clean(entry))
	}
	binds = append(binds, "--bind", l.engine, readyEngine)
	if a := profile.Account.kept(login); a != nil {
		if a.Variable == "" {
			req.Link = a.File
		}
		if login != "" {
			if a.Variable == "" {
				req.LinkTarget = filepath.Join(loginMount, a.Folder, a.File)
			}
			req.Login = a.folder(readyLogin)
			binds = append(binds, "--bind", login, readyLogin)
		}
	}

	return req, binds, nil
}

// renewing is what the egress proxy of an engine on the login folder login is told of its renewals.
func (p *Provider) renewing(a AccountLogin, name v1alpha1.Name, login string) renewing {
	r := renewing{in: &p.renewals, host: a.RenewsAt, workspace: name, file: filepath.Join(login, a.Folder, a.File), within: a.RenewsWithin}
	if a.RenewsUnder != "" {
		r.lock = filepath.Join(login, a.RenewsUnder)
	}

	return r
}

// kept is how the engine keeps the login that is in the host folder login: as Console where that is the one
// there, and as a otherwise. A Bot that leaves a login of the other kind there changes the login's file, whose
// owner the engine is then asked of.
func (a *AccountLogin) kept(login string) *AccountLogin {
	if a == nil || a.Console == nil || login == "" {
		return a
	}
	if info, err := os.Lstat(filepath.Join(login, a.Console.Folder)); err != nil || !info.IsDir() {
		return a
	}
	if info, err := os.Lstat(filepath.Join(login, a.Console.Folder, a.Console.File)); err != nil || !info.Mode().IsRegular() {
		return a
	}

	return a.Console
}

// ConsoleLogin reports whether the login file in the account's login folder is the one of a Console account
// (AccountLogin.Console). A folder that holds the usual login too is not one: no sign-in leaves both, so a
// Bot put the other there. It opens no file and makes no folder.
func (p *Provider) ConsoleLogin(harness, account string) bool {
	dir, err := p.accountFolder(harness, account)
	if err != nil {
		return false
	}
	of := Profiles[harness].Account
	if of.Console == nil || of.kept(dir) != of.Console {
		return false
	}
	_, err = os.Lstat(filepath.Join(dir, of.Folder, of.File))

	return errors.Is(err, fs.ErrNotExist)
}

// signedInAs is how the engine keeps the login that a sign-in of c leaves.
func (a *AccountLogin) signedInAs(c EngineCommand) (*AccountLogin, error) {
	if !c.Console {
		return a, nil
	}
	if a.Console == nil {
		return nil, fmt.Errorf("the engine %q signs in to no Console account", c.Harness)
	}

	return a.Console, nil
}

// folder is the account's login folder as the guest helper readies it at path.
func (a AccountLogin) folder(path string) *guest.LoginFolder {
	return &guest.LoginFolder{Path: path, Folder: a.Folder, File: filepath.Join(a.Folder, a.File), Keep: a.Kept, LockFiles: a.LockFiles, Locks: a.Locks}
}

// ownMounts binds the workspace's own HOME and engine folder, with the engine's configuration
// read-only and empty over it, and the login folder of the account the spec names (bot ADR 0109).
// The person's own engine folder is bound to no workspace.
func (p *Provider) ownMounts(s *sandboxSpec, spec v1alpha1.Spec, l layout) error {
	profile := profileOf(spec)
	login, err := p.namedLogin(spec)
	if err != nil {
		return err
	}
	s.binds = append(s.binds, "--bind", l.home, homePath)
	if login != "" || spec.Labels[LabelEngineHosts] != "" {
		s.loginHosts = profile.Hosts
		if spec.Labels[LabelConfined] != "" {
			s.loginHosts = profile.WorkHosts
		}
	}
	if profile.Login == "" {
		return nil
	}
	target := filepath.Join(homePath, profile.Login)
	binds, placeholders, err := configMounts(l.engine, target, slices.Concat(profile.Config, profile.OwnConfig), l.empty, !s.unsandboxed)
	if err != nil {
		return err
	}
	s.binds = append(append(s.binds, "--bind", l.engine, target), binds...)
	s.placeholders = placeholders
	account := profile.Account.kept(login)
	if account != nil {
		s.binds = append(s.binds, account.settings(l.settings, target)...)
	}
	if login != "" {
		s.login = login
		s.binds = append(s.binds, account.beside(l.settings)...)
		s.env = append(s.env, account.environment())
		if l.egress != "" {
			s.env = append(s.env, map[string]string{loginrenewal.Variable: loginrenewal.URL})
		}
	}

	return nil
}

// environment points the engine at the login folder.
func (a AccountLogin) environment() map[string]string {
	if a.Variable == "" {
		return nil
	}

	env := map[string]string{a.Variable: filepath.Join(loginMount, a.Folder)}
	maps.Copy(env, a.Env)

	return env
}

// beside binds the folders of the account's configuration in the login folder, written below dir, over those
// of the login folder.
func (a AccountLogin) beside(dir string) []string {
	var binds []string
	for name := range a.Beside {
		binds = append(binds, "--ro-bind", filepath.Join(dir, besideFolder, filepath.Dir(name)), filepath.Join(loginMount, filepath.Dir(name)))
	}

	return binds
}

// besideFolder is where writeSettings writes AccountLogin.Beside, apart from the Settings.
const besideFolder = "login"

// settings binds the account's configuration entries, written below dir, over the engine folder at
// target.
func (a AccountLogin) settings(dir, target string) []string {
	var binds []string
	for name := range a.Settings {
		binds = append(binds, "--ro-bind", filepath.Join(dir, name), filepath.Join(target, name))
	}

	return binds
}

// writeSettings writes the account's configuration entries below dir, which no sandbox writes in.
func (a AccountLogin) writeSettings(dir string) error {
	files := maps.Clone(a.Settings)
	if files == nil {
		files = map[string]string{}
	}
	for name, content := range a.Beside {
		files[filepath.Join(besideFolder, name)] = content
	}
	for name, content := range files {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(file, []byte(content), 0o400); err != nil {
			return err
		}
	}

	return nil
}
