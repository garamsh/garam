package loginrun

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/claudeadapter"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

const (
	// ownerTimeout is when one question of whose a login is is given up, as soon as the engine renews no login
	// (hostworkspace.EngineCommand's Enough). It leaves claudeOwnerScript all it waits for.
	ownerTimeout = 150 * time.Second
	// codeTimeout is how long an engine may take to take a pasted code. Claude Code asks again for a code
	// it does not take, and does not end.
	codeTimeout = 90 * time.Second
	// placeTimeout is how long the place may take to put the new login in its place: a question of whose
	// the old one is goes on to its end, and then the account's workspaces end.
	placeTimeout = ownerTimeout + hostworkspace.EnoughWaits + 30*time.Second
	// stopGrace is how long a workspace on a login that is not the account's gets to end.
	stopGrace = 5 * time.Second
)

// Engines runs the engines' own commands on the place's login folders, each in a sandbox of Provider's
// (bot ADR 0109). It is a daemon.LoginEngine.
type Engines struct {
	// Provider keeps the place's workspaces, and Isolated those with no network where there is one.
	Provider, Isolated *hostworkspace.Provider
	// OwnerTimeout is ownerTimeout where it is zero.
	OwnerTimeout time.Duration
	// Callback is the loopback address a browser sign-in is returned to, codexCallbackHost where it is
	// empty.
	Callback string

	mu sync.Mutex
	// fits is the Claude Code that was last seen to take a login from a login folder.
	fits *claudeProgram

	// looking is held by the one look at Claude Code's confinement, and seen, which confined guards, is what
	// the last one found.
	looking  turn
	confined sync.Mutex
	seen     *confinement
}

// claudeProgram is one installed Claude Code: an update writes another file or changes this one. Where
// the file is a script, which an update of what it starts leaves as it is, version is what it answers.
type claudeProgram struct {
	file    string
	info    os.FileInfo
	version string
}

func (c *claudeProgram) is(other claudeProgram) bool {
	return c != nil && c.version == other.version && c.isFile(other.file, other.info)
}

// isFile is is of what the file system says alone.
func (c *claudeProgram) isFile(file string, info os.FileInfo) bool {
	return c.file == file && os.SameFile(c.info, info) && c.info.Size() == info.Size() && c.info.ModTime().Equal(info.ModTime())
}

// notThere is why a place takes no account of an engine that lacks the programs missing, by whether it
// is one that fetches them.
func notThere(missing []string, fetches bool) error {
	why := "is not on the system's paths, or links to a file no bot sees"
	if fetches {
		why = "has not been downloaded"
	}
	return fmt.Errorf("%w: %s %s", daemon.ErrNoEngine, strings.Join(missing, " and "), why)
}

// madeUpLogin is a login of nobody's, in the form Claude Code (2.1.354) keeps one.
const madeUpLogin = `{"claudeAiOauth":{"accessToken":"made-up","refreshToken":"made-up","expiresAt":4102444800000,"scopes":["user:inference","user:profile"],"subscriptionType":"max"}}`

// Takes sees whether the engine takes a login from a login folder. The
// variable that points Claude Code at one is in no documentation of it,
// so each installed file of it is asked twice whether it is signed in:
// on a folder with no login and on one with a made-up login. It reaches
// no provider. Codex takes its login through a link, which its version
// cannot end. Of another engine only its programs are looked for, the
// sign-in's and the adapter's (engineprograms).
func (e *Engines) Takes(ctx context.Context, harness string) error {
	if harness != hostworkspace.ClaudeHarness {
		if missing := e.Provider.MissingPrograms(harness); len(missing) > 0 {
			return notThere(missing, e.Provider.FetchesEngines())
		}
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, ownerTimeout)
	defer cancel()
	program, err := e.installed(ctx)
	if err != nil {
		return err
	}
	if e.fits.is(program) {
		return nil
	}
	for _, login := range [][]byte{nil, []byte(madeUpLogin)} {
		status, err := askStatus(func(stdout io.Writer) error {
			_, err := e.Provider.TryLogin(ctx, hostworkspace.EngineCommand{
				Harness: harness, Stdout: stdout, Args: []string{"auth", "status", "--json"},
			}, login)
			return err
		})
		if err != nil {
			return err
		}
		if *status.LoggedIn != (login != nil) {
			return daemon.ErrLoginUnsupported
		}
	}
	e.fits = &program

	return nil
}

// claudeFile is the file of the Claude Code installed now, and daemon.ErrNoEngine where there is none.
func (e *Engines) claudeFile() (claudeProgram, error) {
	file, info, err := e.Provider.ClaudeProgram()
	if errors.Is(err, hostworkspace.ErrNoProgram) {
		err = daemon.ErrNoEngine
	}

	return claudeProgram{file: file, info: info}, err
}

// installed is the Claude Code installed now.
func (e *Engines) installed(ctx context.Context) (claudeProgram, error) {
	program, err := e.claudeFile()
	if err != nil {
		return claudeProgram{}, err
	}
	program.version, err = e.scriptVersion(ctx, program.file)

	return program, err
}

// scriptVersion is what Claude Code answers for its version where its file is a script, and empty where
// it is a program of its own.
func (e *Engines) scriptVersion(ctx context.Context, file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	start := make([]byte, 2)
	if n, err := io.ReadFull(f, start); err != nil && n == 0 && !errors.Is(err, io.EOF) {
		return "", err
	}
	if string(start) != "#!" {
		return "", nil
	}
	out := &hostworkspace.Bounded{Left: maxAnswer}
	_, err = e.Provider.TryLogin(ctx, hostworkspace.EngineCommand{
		Harness: hostworkspace.ClaudeHarness, Stdout: out, Args: []string{"--version"},
	}, nil)

	return out.String(), err
}

func (e *Engines) providers() []*hostworkspace.Provider {
	if e.Isolated == nil {
		return []*hostworkspace.Provider{e.Provider}
	}

	return []*hostworkspace.Provider{e.Provider, e.Isolated}
}

// File is hostworkspace.Provider.LoginFile.
func (e *Engines) File(ctx context.Context, harness, account string) (hostworkspace.LoginFile, error) {
	return e.Provider.LoginFile(ctx, harness, account)
}

// Console is hostworkspace.Provider.ConsoleLogin.
func (e *Engines) Console(harness, account string) bool {
	return e.Provider.ConsoleLogin(harness, account)
}

// Running names the Bots whose workspaces run on the account.
func (e *Engines) Running(ctx context.Context, harness, account string) ([]string, error) {
	var bots []string
	for _, p := range e.providers() {
		all, err := p.List(ctx)
		if err != nil {
			return nil, err
		}
		for _, ws := range all {
			of := ws.Spec.Labels[hostworkspace.HarnessLabel]
			if of == "" {
				of = hostworkspace.ClaudeHarness
			}
			if of == harness && ws.Spec.Labels[hostworkspace.LabelAccount] == account && ws.Status.Phase == workspace.PhaseRunning {
				bots = append(bots, ws.Spec.Labels[hostworkspace.LabelBotName])
			}
		}
	}
	slices.Sort(bots)

	return slices.Compact(bots), nil
}

// Stop ends every workspace that runs on the account.
func (e *Engines) Stop(ctx context.Context, harness, account string) error {
	var errs []error
	for _, p := range e.providers() {
		errs = append(errs, p.StopAccount(ctx, harness, account, stopGrace))
	}

	return errors.Join(errs...)
}

// DropSignIns is hostworkspace.Provider.DropSignIns.
func (e *Engines) DropSignIns(ctx context.Context, harness string, held func(account string) bool) error {
	return e.Provider.DropSignIns(ctx, harness, held)
}

// Owner asks the engine whose login the account's is.
func (e *Engines) Owner(ctx context.Context, harness, account string, ask daemon.OwnerQuestion) (daemon.LoginOwner, error) {
	limit := cmp.Or(e.OwnerTimeout, ownerTimeout)
	ctx, cancel := context.WithTimeout(ctx, limit+hostworkspace.EnoughWaits)
	defer cancel()
	late := newEnough()
	defer time.AfterFunc(limit, late.said).Stop()
	if harness == hostworkspace.ClaudeHarness {
		return e.claudeOwner(ctx, account, late)
	}

	return e.codexOwner(ctx, harness, account, ask, late)
}

// enough ends an engine's command once it renews no login (hostworkspace.EngineCommand).
type enough struct {
	once sync.Once
	c    chan struct{}
}

func newEnough() *enough { return &enough{c: make(chan struct{})} }

func (e *enough) said() { e.once.Do(func() { close(e.c) }) }

// claudeRefused is what Claude Code (2.1.354) writes to its debug log where its provider refused the
// access token or the renewal token. No other failure is written so. claudeOwnerScript looks for the same.
var claudeRefused = regexp.MustCompile(`Failed to fetch oauth profile from OAuth token: .*status code 401|OAuth refresh failed \(expected\): .*status code 40[01]`)

// claudeUnnamed is what it writes there where its provider answered that it does not name the token's owner,
// as it may of a Console account's: each refusal but one that asks to be tried again.
var claudeUnnamed = regexp.MustCompile(`Failed to fetch oauth profile from OAuth token: .*status code 4(?:[013-9][0-79]|[13-9]8|2[0-8])\b`)

// claudeOwnerScript has Claude Code, $0, say whose login it holds. `auth status` (2.1.354) asks its
// provider and answers without waiting for it: it names the owner only where a session in the same
// configuration folder was told before, and the folder of an engine command is new. So a session that is
// sent no message, and so asks no model, is kept open beside it, and `auth status` is asked until it names
// the owner or the provider refused the login.
//
// The session renews a login whose access token ends within minutes, and `auth status` is asked once it
// has: that one gives a renewal of its own up after some eight seconds, and loses the login the provider
// renewed meanwhile, as a session does two seconds after it is ended. A session that renews holds
// .oauth_refresh.lock before it answers what it is sent first, gives up after half a minute, and dates the
// lock anew every five seconds: one that was not dated for twelve, or is dated ahead, was left behind.
// The answer is written before the last wait, which changes nothing of it.
//
// Of a Console account's login `auth status` (2.1.358) repeats what the login file says, which a Bot on the
// account can write, and asks the provider nothing. So a first session renews that login where it needs it,
// and is kept open until it has, or said that it could not, where the login ends soon: how long before the end
// it renews is not known, so the wait is bounded. Then the provider is asked as of the other kind, with the
// access token alone, in folders of this sandbox that are gone with it, and the digest of the file is said
// too. A file that could be read for one token here and for another by the engine, one with a character by its
// number or with two of them, has no answer, and neither has a login that ended and was not renewed, but where
// the provider refused to.
const claudeOwnerScript = `
final=401
written=
trap 'cat /tmp/log >&2' EXIT
status() { answer=$("$0" --debug-file /tmp/log auth status --json); }
unnamed() {
	case $answer in *'"loggedIn": true'*'"email": null'*) ;; *) return 1 ;; esac
	! grep -qs 'Failed to fetch oauth profile from OAuth token: .*status code '"$final"'\|OAuth refresh failed (expected): .*status code 40[01]' /tmp/log
}
within() { until=$(($(date +%s) + $1)); }
early() { [ $(date +%s) -lt $until ]; }
lock=$CLAUDE_SECURESTORAGE_CONFIG_DIR/.oauth_refresh.lock
renewing() {
	dated=$(stat -c %Y "$lock" 2>/dev/null) || return 1
	age=$(($(date +%s) - dated))
	[ $age -ge -2 ] && [ $age -lt 12 ]
}
renewed() {
	within 45
	while renewing && early; do sleep 0.1; done
}
session() {
	rm -f /tmp/ask /tmp/said
	mkfifo /tmp/ask || exit
	"$0" --debug-file /tmp/log -p --input-format stream-json --output-format stream-json --verbose \
		--strict-mcp-config --tools "" --no-session-persistence </tmp/ask >/tmp/said 2>&1 &
	exec 3>/tmp/ask
	echo '{"type":"control_request","request_id":"1","request":{"subtype":"initialize"}}' >&3
	within 15
	while ! grep -qs '"control_response"' /tmp/said && early && kill -0 $! 2>/dev/null; do sleep 0.1; done
	renewed
}
over() {
	renewed
	exec 3>&-
	wait $!
}
if [ -n "$ANTHROPIC_CONFIG_DIR" ]; then
	lock=$ANTHROPIC_CONFIG_DIR/credentials.lock
	file=$ANTHROPIC_CONFIG_DIR/credentials/$ANTHROPIC_PROFILE.json
	final='4\([013-9][0-79]\|[13-9]8\|2[0-8]\)'
	unsaid() {
		printf '{"loggedIn": true, "authMethod": "claude.ai"}'
		exit 0
	}
	look() {
		kept=$(cat "$file" 2>/dev/null)
		expires=$(printf '%s\n' "$kept" | sed -n 's/.*"expires_at" *: *\([0-9]*\).*/\1/p')
	}
	ending() { look; [ -n "$kept" ] && [ "${expires:-0}" -le $(($(date +%s) + $1)) ]; }
	refused() { grep -qs 'User OAuth refresh failed (HTTP 40[01])\|has expired and no refresh is available' /tmp/log; }
	session
	within 20
	while ending 600 && ! grep -qs 'User OAuth refresh failed\|has expired and no refresh is available' /tmp/log && early && kill -0 $! 2>/dev/null; do sleep 0.2; done
	over
	token=
	if ending 0; then
		refused || unsaid
	elif [ -n "$kept" ]; then
		case $kept in *\\u*) unsaid ;; esac
		[ "$(printf '%s' "$kept" | grep -o '"access_token"' | wc -l)" = 1 ] || unsaid
		token=$(printf '%s\n' "$kept" | sed -n 's/.*"access_token" *: *"\([-A-Za-z0-9._~+/=]*\)".*/\1/p')
		[ -n "$token" ] || unsaid
		written=$(printf '%s' "$kept" | sha256sum | cut -d' ' -f1)
	fi
	unset ANTHROPIC_CONFIG_DIR ANTHROPIC_PROFILE
	export CLAUDE_SECURESTORAGE_CONFIG_DIR=/tmp/asked CLAUDE_CONFIG_DIR=/tmp/asking
	mkdir -p -m 700 /tmp/asked /tmp/asking
	[ -z "$token" ] || printf '{"claudeAiOauth":{"accessToken":"%s","refreshToken":null,"expiresAt":4102444800000,"scopes":["user:profile","user:inference"],"subscriptionType":null}}' "$token" >/tmp/asked/.credentials.json
	lock=/tmp/asked/.oauth_refresh.lock
fi
session
status
within 15
while unnamed && early && kill -0 $! 2>/dev/null; do
	sleep 0.5
	status
done
printf '%s' "$answer"
[ -z "$written" ] || printf '{"written": "%s"}' "$written"
over
exit 0
`

// errUnnamed is an answer of Claude Code that names no owner and no refusal.
var errUnnamed = errors.New("the provider did not tell Claude Code whose login it is")

func (e *Engines) claudeOwner(ctx context.Context, account string, late *enough) (daemon.LoginOwner, error) {
	return claudeAnswer(func(stdout, stderr io.Writer) error {
		_, err := e.Provider.RunEngine(ctx, hostworkspace.EngineCommand{
			Harness: hostworkspace.ClaudeHarness, Account: account, Stdout: stdout, Stderr: stderr, Script: claudeOwnerScript, Enough: late.c,
		})
		return err
	})
}

// claudeAnswer reads `claude auth status`, which run runs. It says the same of a login its provider refused as where it
// could not reach the provider, signed in with no email or organization, so its debug log is asked
// which it was. A log that says neither is no answer. An answer that names the owner is one however run ends.
func claudeAnswer(run func(stdout, stderr io.Writer) error) (daemon.LoginOwner, error) {
	log := &hostworkspace.Bounded{Left: maxAnswer}
	var ended error
	status, err := askStatus(func(stdout io.Writer) error {
		ended = run(stdout, log)
		return nil
	})
	named := err == nil && *status.LoggedIn && status.AuthMethod == "claude.ai" && status.Email != "" && status.OrgID != ""
	switch {
	case ended != nil && !named:
		// What it wrote may be a part of what it had to say.
		return daemon.LoginOwner{}, ended
	case err != nil:
		return daemon.LoginOwner{}, err
	case !*status.LoggedIn || status.AuthMethod != "claude.ai":
		return daemon.LoginOwner{}, daemon.ErrSignedOut
	case !named && status.Written != "" && claudeUnnamed.Match(log.Bytes()):
		if claudeRefused.Match(log.Bytes()) {
			return daemon.LoginOwner{Written: status.Written}, daemon.ErrSignedOut
		}
		return daemon.LoginOwner{Written: status.Written}, errUnnamed
	case (status.Email == "" || status.OrgID == "") && claudeRefused.Match(log.Bytes()):
		return daemon.LoginOwner{}, daemon.ErrSignedOut
	case status.Email == "" || status.OrgID == "":
		return daemon.LoginOwner{}, errUnnamed
	}

	return daemon.LoginOwner{ID: status.Email + "\x00" + status.OrgID, Email: status.Email, Plan: status.plan(), Written: status.Written}, nil
}

// claudeStatus is an answer of `claude auth status --json`, whose LoggedIn is set.
type claudeStatus struct {
	LoggedIn     *bool  `json:"loggedIn"`
	AuthMethod   string `json:"authMethod"`
	Email, OrgID string
	// SubscriptionType is the login's plan.
	SubscriptionType string `json:"subscriptionType"`
	// Written is the digest claudeOwnerScript says of a Console account's login file.
	Written string `json:"-"`
}

func (s claudeStatus) plan() daemon.LoginPlan {
	if slices.Contains(claudeadapter.PersonalPlans, s.SubscriptionType) {
		return daemon.LoginPersonal
	}

	return daemon.LoginShared
}

func askStatus(run func(stdout io.Writer) error) (claudeStatus, error) {
	out := &hostworkspace.Bounded{Left: maxAnswer}
	if err := run(out); err != nil {
		return claudeStatus{}, err
	}
	var status claudeStatus
	var file struct{ Written string }
	answers := json.NewDecoder(bytes.NewReader(out.Bytes()))
	err := answers.Decode(&status)
	if err == nil {
		if err = answers.Decode(&file); errors.Is(err, io.EOF) {
			err = nil
		}
	}
	if err != nil || status.LoggedIn == nil {
		return claudeStatus{}, errors.New("the answer of Claude Code is not one of auth status")
	}
	status.Written = file.Written

	return status, nil
}

// usageTimeout is how long Codex may take to say how much of its limits is used, once it said whose the
// login is. The Bot that waits for the owner waits for it too, and goes on without it.
const usageTimeout = 10 * time.Second

// The ids of what the app server of Codex is asked.
const (
	askAccount = 2
	askUsage   = 3
)

// codexOwner reads account/read of `codex app-server`, and then account/rateLimits/read where the usage is
// asked for. Either question may have Codex renew the login, and it may begin another renewal as it answers, so
// it is ended only once none is under way, but for a login that ended.
func (e *Engines) codexOwner(ctx context.Context, harness, account string, question daemon.OwnerQuestion, late *enough) (daemon.LoginOwner, error) {
	in, ask, err := os.Pipe()
	if err != nil {
		return daemon.LoginOwner{}, err
	}
	defer in.Close()
	defer ask.Close()
	if _, err := fmt.Fprintf(ask, `{"id":1,"method":"initialize","params":{"clientInfo":{"name":"garam","version":"1"}}}
{"method":"initialized"}
{"id":%d,"method":"account/read","params":{"refreshToken":%t}}
`, askAccount, question.Renew); err != nil {
		return daemon.LoginOwner{}, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	answers := &rpcAnswers{lines: map[int][]byte{}}
	answers.got = func(id int, line []byte) {
		if id == askAccount {
			_, err := codexAccount(line)
			if errors.Is(err, daemon.ErrSignedOut) {
				cancel()
				return
			}
			if err == nil && question.Usage {
				_, err = fmt.Fprintf(ask, `{"id":%d,"method":"account/rateLimits/read","params":{"excludeResetCreditDetails":true}}`+"\n", askUsage)
				if err == nil {
					time.AfterFunc(usageTimeout, late.said)
					return
				}
			}
		}
		if id == askAccount || id == askUsage {
			late.said()
		}
	}
	_, err = e.Provider.RunEngine(ctx, hostworkspace.EngineCommand{Harness: harness, Account: account, Args: []string{"app-server"}, Stdin: in, Stdout: answers, Enough: late.c})
	raw := answers.of(askAccount)
	if raw == nil {
		return daemon.LoginOwner{}, errors.Join(errors.New("codex did not say whose login it runs on"), err)
	}
	owner, err := codexAccount(raw)
	if err != nil {
		return daemon.LoginOwner{}, err
	}

	return daemon.LoginOwner{ID: owner.user + "\x00" + owner.workspace, Email: owner.email, Usage: codexUsage(answers.of(askUsage), owner.workspace)}, nil
}

// codexLogin is what account/read says of a login.
type codexLogin struct{ user, workspace, email string }

// codexAccount reads the answer of account/read. The user is of the identity token and the workspace of
// the access token the runs send, so both make the owner; renewed first, the login is that of its renewal
// token too.
func codexAccount(raw []byte) (codexLogin, error) {
	var said struct {
		Result *struct {
			Account          json.RawMessage
			UserID           string
			WorkspaceRouting struct{ ChatgptAccountID string }
		}
		Error struct{ Message string }
	}
	err := json.Unmarshal(raw, &said)
	if strings.Contains(said.Error.Message, "missing from routing discovery") {
		// The login names a workspace that its tokens do not reach, so a run on it is refused too.
		return codexLogin{}, daemon.ErrSignedOut
	}
	if err != nil || said.Result == nil {
		return codexLogin{}, errors.New("codex answered that it could not tell whose login it runs on")
	}
	r := said.Result
	switch {
	case len(r.Account) == 0 || string(r.Account) == "null":
		return codexLogin{}, daemon.ErrSignedOut
	case r.UserID == "" || r.WorkspaceRouting.ChatgptAccountID == "":
		return codexLogin{}, errors.New("codex named no user or no workspace of its login")
	}

	var known struct{ Email string }
	_ = json.Unmarshal(r.Account, &known)

	return codexLogin{user: r.UserID, workspace: r.WorkspaceRouting.ChatgptAccountID, email: known.Email}, nil
}

// codexWindow is one usage limit of Codex 0.179.0, its reset a Unix time in seconds.
type codexWindow struct {
	UsedPercent        *float64
	WindowDurationMins int64
	ResetsAt           int64
}

// codexWindows are the limits that are kept, by how many minutes each counts over.
var codexWindows = map[int64]string{
	5 * 60: accounts.WindowFiveHour, 7 * 24 * 60: accounts.WindowWeek, 30 * 24 * 60: accounts.WindowMonth,
}

// codexUsage reads the answer of account/rateLimits/read, nothing where there is none, it is an error or it
// is another workspace's. A limit over any other window is left out.
func codexUsage(raw []byte, workspace string) []accounts.Usage {
	var said struct {
		Result struct {
			AccountID  string
			RateLimits struct{ Primary, Secondary *codexWindow }
		}
	}
	if json.Unmarshal(raw, &said) != nil || said.Result.AccountID != "" && said.Result.AccountID != workspace {
		return nil
	}
	var used []accounts.Usage
	for _, w := range []*codexWindow{said.Result.RateLimits.Primary, said.Result.RateLimits.Secondary} {
		if w == nil || w.UsedPercent == nil || *w.UsedPercent < 0 || codexWindows[w.WindowDurationMins] == "" {
			continue
		}
		percent := min(*w.UsedPercent, 100)
		u := accounts.Usage{Window: codexWindows[w.WindowDurationMins], Percent: &percent, Limited: percent == 100}
		if w.ResetsAt > 0 {
			at := time.Unix(w.ResetsAt, 0).UTC()
			u.ResetsAt = &at
		}
		used = append(used, u)
	}

	return used
}

// maxAnswer bounds what is kept of an engine's answer.
const maxAnswer = 1 << 20

// rpcAnswers keeps the lines of an app server's output that answer a call, by its id, and calls got with
// each.
type rpcAnswers struct {
	got func(id int, line []byte)

	mu      sync.Mutex
	pending []byte
	lines   map[int][]byte
}

func (a *rpcAnswers) Write(p []byte) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pending = append(a.pending, p...)
	for {
		line, rest, ok := bytes.Cut(a.pending, []byte("\n"))
		if !ok {
			break
		}
		a.pending = rest
		var head struct{ ID *int }
		if json.Unmarshal(line, &head) == nil && head.ID != nil && a.lines[*head.ID] == nil {
			a.lines[*head.ID] = slices.Clone(line)
			a.got(*head.ID, line)
		}
	}
	if len(a.pending) > maxAnswer {
		a.pending = nil
	}

	return len(p), nil
}

func (a *rpcAnswers) of(id int) []byte {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.lines[id]
}

// signInTimeout bounds how long a sign-in run may take to print its address. A person has the
// session's own ten minutes (v1alpha1.CodeWait, LOGIN-8) to finish the login.
const signInTimeout = 60 * time.Second

// SignIn starts the engine's own sign-in: Claude Code's, which takes the code its page shows, or
// Codex's, which ends by itself. method is v1alpha1.MethodConsole for Claude Code's sign-in to a Console
// account, v1alpha1.MethodBrowser for Codex's that returns the person's browser to this PC, and empty for
// the engine's usual one, which for Codex is its device sign-in. The browser's is the device sign-in too
// where the port is taken or the engine names another address than the daemon listens at (bot ADR 0139).
func (e *Engines) SignIn(ctx context.Context, harness, account, method string, hooks daemon.LoginSignInHooks) (daemon.LoginSignIn, error) {
	if method != v1alpha1.MethodBrowser {
		return e.signIn(ctx, harness, account, method, hooks, nil)
	}
	// The browser is taken back from the user who asked alone.
	owner, known := v1alpha1.Peer(ctx)
	if !known {
		return e.signIn(ctx, harness, account, "", hooks, nil)
	}
	address := e.Callback
	if address == "" {
		address = codexCallbackHost
	}
	back, err := listenCallback(address, owner)
	if err != nil {
		// Something else holds the port.
		return e.signIn(ctx, harness, account, "", hooks, nil)
	}
	run, err := e.signIn(ctx, harness, account, "", hooks, back)
	switch {
	case err == nil && comesBack(run.URL()):
		return run, nil
	case err == nil:
		run.End()
	case ctx.Err() != nil:
		return nil, errors.Join(err, hooks.Ended(false))
	}

	return e.signIn(ctx, harness, account, "", hooks, nil)
}

// comesBack says that the sign-in page at address is the provider's and sends the browser back to where
// the daemon listens.
func comesBack(address string) bool {
	page, err := url.Parse(address)

	return err == nil && page.Scheme == "https" && page.Host == codexPageHost && page.Query().Get("redirect_uri") == codexRedirect
}

// SignOut runs the engine's own logout on the account's login folder, where it has one.
func (e *Engines) SignOut(ctx context.Context, harness, account string) error {
	var args []string
	switch harness {
	case hostworkspace.ClaudeHarness:
		args = []string{"auth", "logout"}
	case hostworkspace.CodexHarness:
		args = []string{"logout"}
	default:
		return nil
	}
	code, err := e.Provider.RunEngine(ctx, hostworkspace.EngineCommand{Harness: harness, Account: account, Args: args})
	if err == nil && code != 0 {
		err = fmt.Errorf("the logout ended with %d", code)
	}

	return err
}

// signIn runs one sign-in of the engine, returned to by way of back where that is not nil, which it
// closes. A run returned to that way whose address does not come back there ends nothing: hooks.Ended
// is not called for it, so that another sign-in can take its place.
func (e *Engines) signIn(ctx context.Context, harness, account, method string, hooks daemon.LoginSignInHooks, back *callback) (daemon.LoginSignIn, error) {
	closeBack := func() {
		if back != nil {
			back.close()
		}
	}
	in, codes, err := os.Pipe()
	if err != nil {
		closeBack()
		if back != nil {
			return nil, err
		}
		return nil, errors.Join(err, hooks.Ended(false))
	}
	run := &engineSignIn{codes: codes, seen: make(chan struct{}), left: make(chan struct{}), done: make(chan struct{})}
	c := hostworkspace.EngineCommand{Harness: harness, Account: account, Stdin: in, Stdout: run, Stderr: run, Place: hooks.Place, Left: func() { closeBack(); close(run.left) }}
	device := harness != hostworkspace.ClaudeHarness
	var console *consoleTalk
	switch {
	case method == v1alpha1.MethodConsole:
		console = &consoleTalk{run: run, to: codes}
		run.hand = console.code
		c.Console, c.Args, c.Env, c.Stdout, c.Stderr = true, consoleArgs, map[string]string{}, console, nil
	case back != nil:
		c.Args, c.Env = []string{"login"}, map[string]string{}
		c.Loopback, c.Reach = codexCallbackPort, back.reach
	case device:
		c.Args, c.Env = []string{"login", "--device-auth"}, map[string]string{}
		run.code = deviceCode
	default:
		c.Args = []string{"auth", "login"}
		c.Env = map[string]string{"CLAUDE_CODE_FULL_SIGN_IN_LINK": "1"}
		run.again = codeAgain
	}
	// No browser of the person's opens from the sandbox.
	c.Env["BROWSER"] = "/bin/true"
	var others []*hostworkspace.Provider
	if e.Isolated != nil {
		others = append(others, e.Isolated)
	}
	runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), v1alpha1.CodeWait+codeTimeout+placeTimeout)
	run.cancel = cancel
	go func() {
		defer close(run.done)
		defer cancel()
		code, err := e.Provider.SignIn(runCtx, c, others...)
		closeBack()
		_, _ = in.Close(), codes.Close()
		if err == nil && code != 0 {
			err = fmt.Errorf("the sign-in ended with %d", code)
		}
		if back != nil && !comesBack(run.URL()) {
			run.err = err
			return
		}
		run.err, run.endErr = err, hooks.Ended(err == nil)
	}()
	if console != nil {
		if err := console.begin(); err != nil {
			run.End()
			return nil, errors.New("the engine's sign-in ended before it was asked for an address")
		}
	}
	timeout := time.NewTimer(signInTimeout)
	defer timeout.Stop()
	select {
	case <-run.seen:
	case <-run.done:
		if err := run.whyRefused(); err != nil {
			return nil, err
		}
		return nil, errors.New("the engine's sign-in ended before it showed an address")
	case <-timeout.C:
		run.End()
		return nil, fmt.Errorf("%w: it showed no address", daemon.ErrSignInTimedOut)
	case <-ctx.Done():
		run.End()
		return nil, ctx.Err()
	}
	if device {
		return &engineDeviceSignIn{run}, nil
	}

	return run, nil
}

// deviceCode is the code of a device sign-in, on a line of its own.
var deviceCode = regexp.MustCompile(`^[A-Z0-9]{4}-[A-Z0-9]{4,6}$`)

// codeAgain is what Claude Code (2.1.354) says of a code it does not take: of one that is not whole,
// after which it waits for another, and of one that is not of this sign-in or that its provider
// refused, with which it ends.
var codeAgain = regexp.MustCompile(`(?i)(doesn.t look like|invalid) [a-z ]*code|code wasn.t accepted`)

// engineSignIn is one running sign-in of an engine. It keeps the address and the code of its output
// alone.
type engineSignIn struct {
	cancel context.CancelFunc
	codes  io.WriteCloser
	// code is what the user's code looks like, nil where the engine shows none.
	code *regexp.Regexp
	// again is what the engine says of a pasted code it does not take, nil where it takes none.
	again *regexp.Regexp
	// hand hands the engine the pasted code, nil where it reads it as a line.
	hand func(code string) error
	// seen is closed once the engine showed its address, left once it left a login, and done once that
	// has the account's place or never will.
	seen, left, done chan struct{}
	// err is why no new login has the account's place, and endErr what went wrong after one had. They
	// are set once done is closed.
	err, endErr error

	mu            sync.Mutex
	pending       []byte
	url, userCode string
	shown, given  bool
	// refused is why the run was ended for what the engine said, nil where it was not.
	refused error
}

// errNotCompleted is a sign-in that ended with no new login in the account's place.
var errNotCompleted = errors.New("the engine's sign-in did not complete")

// refuse ends the run for what the engine said: the person starts another with a new address.
func (r *engineSignIn) refuse(why error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.refuseLocked(why)
}

func (r *engineSignIn) refuseLocked(why error) {
	r.refused = why
	r.cancel()
}

func (r *engineSignIn) whyRefused() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.refused
}

func (r *engineSignIn) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pending = append(r.pending, p...)
	for !r.shown {
		i := bytes.IndexAny(r.pending, "\r\n")
		if i < 0 {
			break
		}
		links, text := terminalText(string(r.pending[:i]))
		r.pending = r.pending[i+1:]
		if address, ok := httpsAddress(links, text); ok && r.url == "" {
			r.url = address
		} else if word := strings.TrimSpace(text); r.code != nil && r.code.MatchString(word) {
			r.userCode = word
		}
		if r.url != "" && (r.code == nil || r.userCode != "") {
			r.shown = true
			close(r.seen)
		}
	}
	if r.given && r.again != nil && r.again.Match(r.pending) {
		r.refuseLocked(daemon.ErrCodeRefused)
	}
	if r.shown && !r.given || len(r.pending) > maxAnswer {
		r.pending = nil
	}

	return len(p), nil
}

// URL is the address the engine printed.
func (r *engineSignIn) URL() string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.url
}

// Code hands the engine the pasted code, and answers once the new login has the account's place.
func (r *engineSignIn) Code(code string) error {
	r.mu.Lock()
	r.given = true
	r.mu.Unlock()
	hand := r.hand
	if hand == nil {
		hand = func(code string) error {
			_, err := io.WriteString(r.codes, code+"\n")
			return err
		}
	}
	if err := hand(code); err != nil {
		return errors.New("the engine's sign-in has ended")
	}

	return r.wait(codeTimeout, placeTimeout)
}

// wait waits for the engine to leave a login and then for the login to have the account's place, each
// for as long as it may take.
func (r *engineSignIn) wait(leaves, placed time.Duration) error {
	late := !within(leaves, r.left, r.done) || !within(placed, r.done, nil)
	if late {
		// The new login may have taken the account's place meanwhile.
		r.End()
	}
	r.mu.Lock()
	refused := r.refused
	r.pending = nil
	r.mu.Unlock()
	switch {
	case r.err == nil:
		return r.endErr
	case refused != nil:
		return refused
	case late:
		return daemon.ErrSignInTimedOut
	default:
		return errNotCompleted
	}
}

// within reports whether either came within limit.
func within(limit time.Duration, one, other <-chan struct{}) bool {
	timeout := time.NewTimer(limit)
	defer timeout.Stop()
	select {
	case <-one:
	case <-other:
	case <-timeout.C:
		return false
	}

	return true
}

// End ends the run and waits for it, so that no login takes the account's place afterwards.
func (r *engineSignIn) End() {
	r.cancel()
	<-r.done
}

type engineDeviceSignIn struct{ *engineSignIn }

// UserCode is the code the person types at the address.
func (r *engineDeviceSignIn) UserCode() string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.userCode
}

// Wait waits for the person to finish the sign-in.
func (r *engineDeviceSignIn) Wait(func()) error { return r.wait(v1alpha1.CodeWait, placeTimeout) }
