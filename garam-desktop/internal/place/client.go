// Package place is the desktop app's client of interface 12, the PC
// daemon's local API: HTTP/1.1 and JSON on a Unix socket, written
// against github.com/garamsh/garam/bot/api and held to its client
// suite (ADR-0202 decision 4). It imports nothing of garam's account
// path and holds no token of a bot.
package place

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/lib/errorx"
)

// ErrUnsupported is what Check's error wraps when the daemon serves no
// release of the API this client speaks (VER-3). A daemon that cannot
// be reached is not unsupported, and its error does not wrap this one.
var ErrUnsupported = errors.New("the daemon serves no release of the local API this client speaks")

// ErrDaemonOlder is what an ErrUnsupported also wraps when the daemon,
// not this client, is the side that is behind.
var ErrDaemonOlder = errors.New("the daemon is older than this client")

// ErrUnreachable is what a call's error wraps when the daemon's socket
// does not answer. Its code lets the page word it.
var ErrUnreachable = errorx.NewWithCode(errorx.KindUnavailable,
	"place.unreachable", "reach the daemon", nil)

// ErrNotAdmitted is what a call's error wraps when this account may not
// use the daemon: the socket refuses it, or the daemon does (T-4).
var ErrNotAdmitted = errorx.NewWithCode(errorx.KindPermissionDenied,
	"place.not_admitted", "this account is not admitted to the daemon", nil)

// unanswered is a request the socket did not answer, as cause. Its text
// carries the system's reason alone, without the socket's path or the
// request's address, since it reaches the page (ADR-0202 decision 2).
type unanswered struct {
	cause, err error
}

func (e unanswered) Error() string {
	reason := e.err
	var op *net.OpError
	if errors.As(e.err, &op) && op.Err != nil {
		reason = op.Err
	}
	return e.cause.Error() + ": " + reason.Error()
}

func (e unanswered) Unwrap() []error { return []error{e.cause, e.err} }

// The refusals of a write a caller acts on (T-8).
var (
	// ErrExists is a create of an object the place already holds.
	ErrExists = errorx.New(errorx.KindAlreadyExists,
		"the place already holds the object")
	// ErrChanged is a replace of a revision the object no longer has,
	// or of an object that is gone (OBJ-7).
	ErrChanged = errorx.New(errorx.KindAborted,
		"the object changed since it was read")
	// ErrReadOnly is a write of an object read from a file (OBJ-6).
	ErrReadOnly = errorx.New(errorx.KindFailedPrecondition,
		"the object is read from a file")
	// ErrNotFound is a read of an object the place does not hold.
	ErrNotFound = errorx.New(errorx.KindNotFound,
		"the place holds no such object")
	// ErrOwnerConflict is a write of another owner's object (OBJ-5).
	ErrOwnerConflict = errorx.New(errorx.KindFailedPrecondition,
		"the object has another owner")
)

// maxAnswer bounds an answer read. A message's result is up to
// v1alpha1.MaxBody of text (MSG-5), and JSON spells one byte with up to
// six.
const maxAnswer = 7 * v1alpha1.MaxBody

// The backoff of T-9: from one second, doubling to thirty.
const (
	firstBackoff = time.Second
	lastBackoff  = 30 * time.Second
)

// reliesOn is the release that has every feature this client uses
// (VER-3), but one: it reads a daemon that holds no activity as holding
// none.
const reliesOn = "0.1.0"

// afterCurrentSince is the release that added stopping after the
// current task. An earlier daemon ignores the mode and stops at once
// (STOP-5).
const afterCurrentSince = "0.2.0"

// Sleep waits d and returns the context's error when ctx ends first.
type Sleep func(ctx context.Context, d time.Duration) error

// errNoDaemon is the dial of a Client that has no daemon to reach.
var errNoDaemon = errors.New("this computer runs no daemon")

// Client reads and drives the daemon at the socket T-2 names. It
// keeps no connection between calls, and no state but the order of the
// changes it makes to one Bot.
type Client struct {
	sleep Sleep
	// guard orders the changes of one Bot within this process.
	guard guard
	// mayStart refuses a start of a Bot, and is nil where none does.
	mayStart func(ctx context.Context, name string) error
	// owed holds the Bots a change stopped and the guard kept from
	// being started again.
	owed sync.Map
	// leaving runs before an owner's Bot is deleted, and gone or stayed after it.
	// Both are nil where nothing is kept by a Bot.
	leaving, gone, stayed func(ctx context.Context, name string) error
}

// OnDelete has leaving run before the client deletes an owner's Bot,
// which stays where it fails, gone once the daemon has deleted it, and
// stayed where the daemon refused to. A gone or a stayed that fails is
// logged: what leaving kept is its own to finish. It is called before
// the client is used.
func (c *Client) OnDelete(leaving, gone, stayed func(ctx context.Context, name string) error) {
	c.leaving, c.gone, c.stayed = leaving, gone, stayed
}

// New returns a Client that waits between its attempts by sleep, or by
// the clock where sleep is nil.
func New(sleep Sleep) *Client {
	if sleep == nil {
		sleep = ClockSleep
	}
	return &Client{sleep: sleep}
}

// noDaemon is set in a process whose PC runs no bot.
var noDaemon atomic.Bool

// SetNoDaemon has every call of the process find no daemon without
// looking for one, where none is so: the PC runs no bot.
func SetNoDaemon(none bool) { noDaemon.Store(none) }

// dial connects to the daemon's socket at path.
func dial(ctx context.Context, path string) (net.Conn, error) {
	if noDaemon.Load() {
		return nil, errNoDaemon
	}
	if reach := reached.Load(); reach != nil {
		return (*reach)(ctx)
	}
	return (&net.Dialer{}).DialContext(ctx, "unix", path)
}

// GuardStarts has every later Start ask may first, which refuses by its
// error. It is set before the Client is shared.
func (c *Client) GuardStarts(may func(ctx context.Context, name string) error) {
	c.mayStart = may
}

// ClockSleep is the Sleep of the clock.
func ClockSleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// answer is one answer of the daemon.
type answer struct {
	status     int
	body       []byte
	retryAfter time.Duration
}

// send makes one request without a body.
func send(ctx context.Context, method, path string, query url.Values) (answer, error) {
	return sendBody(ctx, method, path, query, nil, nil)
}

// sendBody makes one request to the socket T-2 names. Each request has
// a connection of its own, closed with its answer, so the transport
// never repeats a request on a connection the daemon closed (CLI-6). A
// nil body sends none.
func sendBody(ctx context.Context, method, path string, query url.Values, header http.Header,
	body []byte) (answer, error) {
	socket := v1alpha1.SocketPath()
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dial(ctx, socket)
		},
	}
	defer transport.CloseIdleConnections()
	target := "http://daemon" + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var content io.Reader
	if body != nil {
		content = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, target, content)
	if err != nil {
		return answer{}, err
	}
	maps.Copy(request.Header, header)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := (&http.Client{Transport: transport}).Do(request)
	if err != nil {
		cause := ErrUnreachable
		if errors.Is(err, fs.ErrPermission) {
			cause = ErrNotAdmitted
		}
		return answer{}, unanswered{cause: cause, err: err}
	}
	defer func() { _ = response.Body.Close() }()
	read, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if err != nil {
		return answer{}, fmt.Errorf("%w: read its answer: %w", ErrUnreachable, err)
	}
	a := answer{status: response.StatusCode, body: read}
	if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && seconds > 0 {
		a.retryAfter = time.Duration(seconds) * time.Second
	}
	return a, nil
}

// failure is the error of an answer other than the one expected (T-8).
func (a answer) failure(method, path string) error {
	var body v1alpha1.Error
	_ = json.Unmarshal(a.body, &body)
	err := fmt.Errorf("%s %s: %d %s: %s", method, path, a.status, body.Error, body.Message)
	var cause error
	switch body.Error {
	case v1alpha1.ErrForbiddenPeer, v1alpha1.ErrToolForbidden, v1alpha1.ErrMemoryForbidden, v1alpha1.ErrScreenForbidden,
		v1alpha1.ErrFoldersForbidden, v1alpha1.ErrStepsForbidden:
		cause = ErrNotAdmitted
	case v1alpha1.ErrToolNotDeclared:
		cause = ErrToolNotDeclared
	case v1alpha1.ErrPreconditionFailed:
		cause = ErrChanged
	case v1alpha1.ErrReadOnly:
		cause = ErrReadOnly
	case v1alpha1.ErrOwnerConflict:
		cause = ErrOwnerConflict
	case v1alpha1.ErrNotFound:
		cause = ErrNotFound
	case v1alpha1.ErrMessageHeld:
		cause = ErrMessageHeld
	case v1alpha1.ErrMessageNotDone:
		cause = ErrMessageNotDone
	case v1alpha1.ErrTrashUnavailable:
		cause = ErrTrashUnavailable
	case v1alpha1.ErrFolderMounted:
		cause = ErrFolderMounted
	case v1alpha1.ErrNoHome:
		cause = ErrNoHome
	case v1alpha1.ErrWorkspaceStopped:
		cause = ErrWorkspaceStopped
	case v1alpha1.ErrMemoryTooLarge:
		cause = ErrMemoryTooLarge
	case v1alpha1.ErrMemoryChanged:
		cause = ErrMemoryChanged
	case v1alpha1.ErrScreenHeld:
		cause = ErrScreenHeld
	case v1alpha1.ErrScreenNotHeld:
		cause = ErrScreenNotHeld
	case v1alpha1.ErrBotBusy:
		cause = ErrScreenBusy
	case v1alpha1.ErrInvalidRequest, v1alpha1.ErrRequestTooLarge:
		cause = ErrInvalid
	default:
		return err
	}
	return fmt.Errorf("%w: %w", cause, err)
}

// Check reads discovery, which every other call reads first, and
// answers nil where the daemon serves a release this client speaks.
func (c *Client) Check(ctx context.Context) error {
	return c.requires(ctx, reliesOn)
}

// requires is Check for a call that relies on the release wanted.
func (c *Client) requires(ctx context.Context, wanted string) error {
	a, err := send(ctx, http.MethodGet, v1alpha1.VersionsPath, nil)
	if err != nil {
		return err
	}
	if a.status != http.StatusOK {
		return a.failure(http.MethodGet, v1alpha1.VersionsPath)
	}
	var versions v1alpha1.Versions
	if err := json.Unmarshal(a.body, &versions); err != nil {
		return fmt.Errorf("read discovery: %w", err)
	}
	served := make([]string, 0, len(versions.Versions))
	for _, v := range versions.Versions {
		if v.Version == v1alpha1.Version && covers(v.SpecRelease, wanted) {
			return nil
		}
		served = append(served, v.Version+" "+v.SpecRelease)
	}
	unsupported := fmt.Errorf("%w: it serves [%s], and this client speaks %s %s", ErrUnsupported,
		strings.Join(served, ", "), v1alpha1.Version, wanted)
	for _, v := range versions.Versions {
		if v.Version == v1alpha1.Version && older(v.SpecRelease, wanted) {
			return fmt.Errorf("%w: %w", ErrDaemonOlder, unsupported)
		}
	}
	return unsupported
}

// covers says whether release has every feature of wanted: the same
// major and a minor no lower. A patch is not compared (VER-3).
func covers(release, wanted string) bool {
	major, minor, ok := majorMinor(release)
	wantMajor, wantMinor, wantOK := majorMinor(wanted)
	return ok && wantOK && major == wantMajor && minor >= wantMinor
}

// older says whether release comes before wanted.
func older(release, wanted string) bool {
	major, minor, ok := majorMinor(release)
	wantMajor, wantMinor, wantOK := majorMinor(wanted)
	return ok && wantOK && (major < wantMajor || major == wantMajor && minor < wantMinor)
}

func majorMinor(release string) (major, minor int, ok bool) {
	parts := strings.Split(release, ".")
	if len(parts) != 3 {
		return 0, 0, false
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, false
	}
	minor, err = strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, false
	}
	return major, minor, true
}

// Claim claims the registration id once, whatever the answer, and
// returns its token (CLI-6). The token is the caller's to hold in
// memory only.
func (c *Client) Claim(ctx context.Context, id string) (string, error) {
	if err := c.Check(ctx); err != nil {
		return "", err
	}
	path := v1alpha1.Prefix + "/registrations/" + url.PathEscape(id) + "/claim"
	a, err := send(ctx, http.MethodPost, path, nil)
	if err != nil {
		return "", err
	}
	if a.status != http.StatusOK {
		return "", a.failure(http.MethodPost, path)
	}
	var claimed v1alpha1.Claimed
	if err := json.Unmarshal(a.body, &claimed); err != nil || claimed.Token == "" {
		return "", errors.Join(errors.New("the claim's answer holds no token"), err)
	}
	return claimed.Token, nil
}

// StopMode says when a stop takes effect (STOP-5). Its zero value is
// StopAfterCurrent, which differs from the API's own default.
type StopMode string

// The modes of a stop.
const (
	StopAfterCurrent StopMode = v1alpha1.StopAfterCurrent
	StopNow          StopMode = v1alpha1.StopNow
)

// Stop stops the Bot name and answers it as the daemon then holds it.
// After the current task, a Bot with one is answered as stopping and
// not yet stopped (STOP-6). A daemon too old to wait for the task is
// reported as ErrUnsupported and not asked to stop.
func (c *Client) Stop(ctx context.Context, name string, mode StopMode) (Bot, error) {
	if mode == "" {
		mode = StopAfterCurrent
	}
	wanted := afterCurrentSince
	if mode == StopNow {
		wanted = reliesOn
	}
	return c.setStopped(ctx, wanted, name, "stop", url.Values{"mode": {string(mode)}})
}

// Start starts the Bot name, which also cancels a pending stop
// (STOP-8), and answers it as the daemon then holds it.
func (c *Client) Start(ctx context.Context, name string) (Bot, error) {
	if c.mayStart != nil {
		if err := c.mayStart(ctx, name); err != nil {
			return Bot{}, err
		}
	}
	return c.setStopped(ctx, reliesOn, name, "start", nil)
}

// startAgain is Start of a Bot a change stopped, which StartOwed makes
// later where the guard refuses it now.
func (c *Client) startAgain(ctx context.Context, name string) error {
	if c.mayStart != nil {
		if err := c.mayStart(ctx, name); err != nil {
			c.owed.Store(name, true)
			return err
		}
	}
	_, err := c.setStopped(ctx, reliesOn, name, "start", nil)
	return err
}

// StartOwed starts the Bot name where a change stopped it and could not
// start it again. A Bot started or stopped since is left as it is.
func (c *Client) StartOwed(ctx context.Context, name string) error {
	if _, owed := c.owed.Load(name); !owed {
		return nil
	}
	return c.startAgain(ctx, name)
}

// setStopped posts the verb of STOP-1 to the Bot name.
func (c *Client) setStopped(ctx context.Context, wanted, name, verb string, query url.Values) (Bot, error) {
	if err := c.requires(ctx, wanted); err != nil {
		return Bot{}, err
	}
	path := objectPath(v1alpha1.KindBot, name) + "/" + verb
	a, err := send(ctx, http.MethodPost, path, query)
	if err != nil {
		return Bot{}, err
	}
	if a.status != http.StatusOK {
		return Bot{}, a.failure(http.MethodPost, path)
	}
	var entry v1alpha1.Entry
	if err := json.Unmarshal(a.body, &entry); err != nil {
		return Bot{}, fmt.Errorf("read the %s's answer: %w", verb, err)
	}
	bot, ok := botOf(entry)
	if !ok {
		return Bot{}, fmt.Errorf("the %s's answer holds no Bot", verb)
	}
	c.owed.Delete(name)
	return bot, nil
}

// Declaration is one object to write, in interface 1's file form. OfBot
// and OfWorkspaceClass make it, so its kind is always its body's. It
// carries no owner marker of its own: an object without one is the
// place's, owner cluster (OWN-1).
type Declaration struct {
	kind, name string
	object     any
}

// OfBot is the declaration of bot.
func OfBot(bot v1alpha1.Bot) Declaration {
	bot.TypeMeta = typeOf(v1alpha1.KindBot)
	return Declaration{kind: v1alpha1.KindBot, name: bot.Name, object: bot}
}

// OfWorkspaceClass is the declaration of class.
func OfWorkspaceClass(class v1alpha1.WorkspaceClass) Declaration {
	class.TypeMeta = typeOf(v1alpha1.KindWorkspaceClass)
	return Declaration{kind: v1alpha1.KindWorkspaceClass, name: class.Name, object: class}
}

func typeOf(kind string) metav1.TypeMeta {
	return metav1.TypeMeta{APIVersion: declared.GroupVersion.String(), Kind: kind}
}

// Create writes an object the place does not hold, and answers what the
// place then holds of it. One it holds is ErrExists.
func (c *Client) Create(ctx context.Context, d Declaration) (Held, error) {
	held, err := c.put(ctx, d, http.Header{"If-None-Match": {"*"}})
	if errors.Is(err, ErrChanged) {
		return Held{}, fmt.Errorf("%w: %v", ErrExists, err)
	}
	return held, err
}

// Replace writes d in place of the whole object at revision, and
// answers what the place then holds of it. An object at another
// revision, or gone, is ErrChanged. A Bot's pending stop changes its
// revision (ACT-7).
func (c *Client) Replace(ctx context.Context, d Declaration, revision string) (Held, error) {
	return c.put(ctx, d, http.Header{"If-Match": {`"` + revision + `"`}})
}

func (c *Client) put(ctx context.Context, d Declaration, condition http.Header) (Held, error) {
	if err := c.Check(ctx); err != nil {
		return Held{}, err
	}
	body, err := json.Marshal(d.object)
	if err != nil {
		return Held{}, errorx.Wrap(err, "write the declaration", errorx.KindInternal)
	}
	path := objectPath(d.kind, d.name)
	a, err := sendBody(ctx, http.MethodPut, path, nil, condition, body)
	if err != nil {
		return Held{}, err
	}
	if a.status != http.StatusOK && a.status != http.StatusCreated {
		return Held{}, a.failure(http.MethodPut, path)
	}
	var entry v1alpha1.Entry
	if err := json.Unmarshal(a.body, &entry); err != nil {
		return Held{}, fmt.Errorf("read the write's answer: %w", err)
	}
	return heldOf(entry), nil
}

func objectPath(kind, name string) string {
	return v1alpha1.Prefix + "/objects/" + url.PathEscape(kind) + "/" + url.PathEscape(name)
}

// Delete deletes the object kind/name as the controller of the
// binding owner (CLI-5).
func (c *Client) Delete(ctx context.Context, owner, kind, name string) error {
	if err := c.Check(ctx); err != nil {
		return err
	}
	path := objectPath(kind, name)
	a, err := send(ctx, http.MethodDelete, path, url.Values{"owner": {owner}})
	if err != nil {
		return err
	}
	if a.status != http.StatusNoContent {
		err := a.failure(http.MethodDelete, path)
		// One answered 404 is gone already, and one the daemon failed
		// at may be.
		if a.status >= http.StatusBadRequest && a.status < http.StatusInternalServerError && a.status != http.StatusNotFound {
			err = &refusal{err}
		}
		return err
	}
	return nil
}

// refusal is a delete the daemon refused: the object is still held.
type refusal struct{ error }

func (r *refusal) Unwrap() error { return r.error }

// Wait waits d, or until ctx ends, as the client waits between two asks.
func (c *Client) Wait(ctx context.Context, d time.Duration) error {
	return c.sleep(ctx, d)
}
