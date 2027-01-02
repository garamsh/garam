package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/garamsh/garam/bot/api/hubtool"
	interface8 "github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/internal/harnesscontext"
	"github.com/garamsh/garam/bot/pkg/toolproxy"

	"github.com/garamsh/garam/bot/operator/internal/bodytoken"
	"github.com/garamsh/garam/bot/operator/internal/bottasks"
	"github.com/garamsh/garam/bot/operator/internal/bottoken"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
	"github.com/garamsh/garam/bot/operator/internal/runstate"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

const (
	// toolTokenLife is the life of a token of the task tools: short, as the workspace that holds it runs
	// code the place does not trust.
	toolTokenLife = 10 * time.Minute
	// toolWarming is how long after a start a token of the start before is answered to try again: a
	// workspace obtains a new one once its Bot's credential is issued again, which may take that long.
	toolWarming = 10 * time.Minute
	// unreadSettle is how long after a Bot was answered no task tools for want of the declarations its
	// calls are still taken for unread: the workspace read and the tokens call of one renewal are two.
	unreadSettle = 30 * time.Second
	// dropWait is how long a way's opening waits for the gateways to drop the tokens of the run before. They
	// answer at once, and one that does not is waited for by the workspace's asking again.
	dropWait = 3 * time.Second
)

// errBotsNotRead is a Bot asked for before the declarations were read since this start.
var errBotsNotRead = errors.New("the cluster's declarations are not read yet")

// errBotPending is a declared Bot asked for before a pass has found it applied.
var errBotPending = errors.New("the Bot's declaration is not applied yet")

// hubBots answers the task tools the Bots this record applied from its declarations.
type hubBots struct {
	record       string
	declarations declaration.Service
	bots         workspaceaccess.Bots
}

var _ bottasks.Bots = hubBots{}

// Bot implements bottasks.Bots: the Bot of bot's namespace, name and uid, where this record applied it
// from a declaration it holds now, and errBotPending where a declaration held names it and no pass has
// found it applied yet.
func (h hubBots) Bot(ctx context.Context, bot toolproxy.Bot) (bottasks.Bot, bool, error) {
	if _, read := h.declarations.Status(); !read {
		return bottasks.Bot{}, false, errBotsNotRead
	}
	applied, ok := h.declarations.Bot(bot.Namespace, bot.Name)
	if !ok || applied.UID != bot.UID {
		if h.declarations.Declares(bot.Namespace, bot.Name) {
			return bottasks.Bot{}, false, errBotPending
		}
		return bottasks.Bot{}, false, nil
	}
	declared, ok, err := h.bots.Bot(ctx, workspaceaccess.Bot{Namespace: bot.Namespace, Name: bot.Name})
	if err != nil || !ok || declared.UID != bot.UID {
		return bottasks.Bot{}, false, err
	}
	grn := applied.GRN
	if grn == "" {
		made, err := bottoken.BotGRN(h.record, applied.DeclarationID)
		if err != nil {
			return bottasks.Bot{}, false, err
		}
		grn = string(made)
	}
	names := h.declarations.Names()
	return bottasks.Bot{
		GRN: grn, Name: bot.Name, Role: declared.Role,
		Organization: names.Organization, Cluster: names.Cluster,
	}, true, nil
}

// errRunTokenHeld is a way asked for while a gateway may still send a token of the run before.
var errRunTokenHeld = errors.New("a gateway may still hold a token of the run before")

// runTokens are the tokens the egress gateways hold of the Bots' runs, by the Bots' uid. tokenbroker.Broker is
// one.
type runTokens interface {
	// Discard has the gateways drop those of the Bot's runs that ended.
	Discard(uid string)
	// Wait waits until none may send one, or until ctx ends, and answers how much longer one may.
	Wait(ctx context.Context, uid string) time.Duration
}

// taskTools is the connector's controller-mode tools: what interface 7 answers of them, and the surface
// the tool proxy relays to. Its fields are bound by connectGaram before anything is served, and while
// they are not, as with garam off, it serves no Bot.
type taskTools struct {
	bots       bottasks.Bots
	controller *toolproxy.Controller
	// gateways hold the tokens of the runs the ways are of, nil where the connector issues them none.
	gateways runTokens
	// runs is what garam says of the runs the ways are of, and named the Bots whose ways were opened, by their uid.
	runs  *runstate.Runs
	named sync.Map
	// unread is when a Bot was last answered no task tools for want of the declarations, in Unix
	// nanoseconds.
	unread atomic.Int64
	log    *slog.Logger
	// told holds each Bot's uid and reason already logged as answered no task tools.
	told sync.Map
}

var (
	_ workspaceaccess.ControllerIssuer = (*taskTools)(nil)
	_ bodytoken.Ways                   = (*taskTools)(nil)
)

// bind makes the task tools over cfg, their surface signing with a key made now, and the word of garam on each run
// over runs, whose ends are the surface's.
func (t *taskTools) bind(cfg bottasks.Config, runs runstate.Config, log *slog.Logger) error {
	cfg.Stands, cfg.Allow = t.Stands, t.allow
	service, err := bottasks.NewService(cfg)
	if err != nil {
		return err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("make the tool tokens' key: %w", err)
	}
	controller, err := toolproxy.NewController(toolproxy.ControllerConfig{
		Sink: service, SigningKey: key, TokenLife: toolTokenLife, Warming: toolWarming, Now: cfg.Now, Log: log,
		AlwaysLoaded: harnesscontext.AlwaysLoaded,
	})
	if err != nil {
		return err
	}
	runs.End, runs.Dropped, runs.Log = controller.EndRun, t.discard, log
	if t.runs, err = runstate.New(runs); err != nil {
		return err
	}
	t.bots, t.controller, t.log = cfg.Bots, controller, log
	return nil
}

// Stands is whether run of the Bot of uid stands by garam's word, which ends one that does not.
func (t *taskTools) Stands(ctx context.Context, uid, run string) bool {
	bot, ok := t.botAt(ctx, uid)
	return ok && t.runs.Stands(ctx, bot, run)
}

// allow is what run of the Bot of uid may use of garam's tools by garam's word, and nil where nothing bounds it.
func (t *taskTools) allow(ctx context.Context, uid, run string) (*hubtool.Allow, error) {
	bot, ok := t.botAt(ctx, uid)
	if !ok {
		return nil, runstate.ErrUnsaid
	}
	return t.runs.Allow(ctx, bot, run)
}

// Held has garam asked about run of the Bot of uid until until, while a gateway may use a token of it.
func (t *taskTools) Held(ctx context.Context, uid, run string, until time.Time) {
	if bot, ok := t.botAt(ctx, uid); ok {
		t.runs.Held(bot, run, until)
	}
}

// botAt is the Bot of uid, and false for one no way was opened of here, which is at no run.
func (t *taskTools) botAt(ctx context.Context, uid string) (runstate.Bot, bool) {
	named, ok := t.named.Load(uid)
	if !ok {
		return runstate.Bot{}, false
	}
	bot, _ := named.(toolproxy.Bot)
	held, ok, err := t.bots.Bot(ctx, bot)
	return runstate.Bot{Namespace: bot.Namespace, Name: bot.Name, UID: uid, GRN: held.GRN}, ok && err == nil
}

// Reserved implements workspaceaccess.ControllerIssuer: while the task tools are bound, their entry's
// name is garam's, so no declared server of that name is reached in its place.
func (t *taskTools) Reserved() []string {
	if t.controller == nil {
		return nil
	}
	return []string{bottasks.Tool}
}

// Served implements workspaceaccess.ControllerIssuer. A Bot the cluster's declarations are not yet read
// for is served none, so its other tools are answered meanwhile. A declared Bot not yet applied is
// served them, and its token waits (ControllerToken): a session is opened with its tools once, so it
// is not to be opened before they can be named.
func (t *taskTools) Served(ctx context.Context, bot workspaceaccess.Bot, uid string) ([]string, error) {
	if t.controller == nil {
		return nil, nil
	}
	_, ok, err := t.bots.Bot(ctx, toolproxy.Bot{Namespace: bot.Namespace, Name: bot.Name, UID: uid})
	switch {
	case errors.Is(err, errBotsNotRead):
		t.unread.Store(time.Now().UnixNano())
		t.servedNone(bot, uid, errBotsNotRead.Error())
		return nil, nil
	case errors.Is(err, errBotPending):
	case err != nil:
		return nil, err
	case !ok:
		t.servedNone(bot, uid, "no declaration this cluster holds names the Bot as applied")
		return nil, nil
	}
	return []string{bottasks.Tool}, nil
}

// servedNone logs, once for each reason, that bot is answered no task tools.
func (t *taskTools) servedNone(bot workspaceaccess.Bot, uid, reason string) {
	if _, told := t.told.LoadOrStore(uid+" "+reason, true); !told {
		t.log.Info("the Bot is answered no garam tools", "namespace", bot.Namespace, "bot", bot.Name, "reason", reason)
	}
}

// Unread implements workspaceaccess.ControllerIssuer.
func (t *taskTools) Unread(ctx context.Context, bot workspaceaccess.Bot, uid string) bool {
	if t.controller == nil {
		return false
	}
	if last := t.unread.Load(); last != 0 && time.Since(time.Unix(0, last)) < unreadSettle {
		return true
	}
	_, _, err := t.bots.Bot(ctx, toolproxy.Bot{Namespace: bot.Namespace, Name: bot.Name, UID: uid})
	return errors.Is(err, errBotsNotRead)
}

// ControllerToken implements workspaceaccess.ControllerIssuer.
func (t *taskTools) ControllerToken(
	ctx context.Context, bot workspaceaccess.Bot, uid, tool string,
) (access.Token, error) {
	return t.issue(ctx, bot, uid, func(ctx context.Context, bot toolproxy.Bot) (string, time.Duration, error) {
		return t.controller.Issue(ctx, bot, tool)
	})
}

// stopRuns has workspaces stop the ones of a Bot. Where the connector serves none, no Bot has a run here.
func stopRuns(workspaces workspaceaccess.Service) func(ctx context.Context, bot runstate.Bot, still func() bool) error {
	return func(ctx context.Context, bot runstate.Bot, still func() bool) error {
		if workspaces == nil {
			return nil
		}
		return workspaces.StopWorkspaces(ctx, workspaceaccess.Bot{Namespace: bot.Namespace, Name: bot.Name}, bot.UID, still)
	}
}

// WayToken implements workspaceaccess.ControllerIssuer. It opens none while a gateway may send a token of a
// run that ended, which would then be the next run's, and none for a run garam says does not stand.
func (t *taskTools) WayToken(
	ctx context.Context, bot workspaceaccess.Bot, uid, tool, way, run string,
) (access.Token, error) {
	if t.gateways != nil {
		dropped, cancel := context.WithTimeout(ctx, dropWait)
		defer cancel()
		if still := t.gateways.Wait(dropped, uid); still > 0 {
			return access.Token{}, workspaceaccess.RetryError{Err: errRunTokenHeld, Wait: still}
		}
	}
	if t.runs != nil && t.runs.Over(uid, run) {
		return access.Token{}, workspaceaccess.ErrRunOver
	}
	return t.issue(ctx, bot, uid, func(ctx context.Context, bot toolproxy.Bot) (string, time.Duration, error) {
		token, life, err := t.controller.IssueOf(ctx, bot, tool, way, run)
		if err != nil {
			return "", 0, err
		}
		t.named.Store(uid, bot)
		if !t.runs.Began(uid, run) {
			// garam said so while the way was opened, which then outlived the end of the run's ways.
			t.controller.EndWay(uid, way)
			t.discard(uid)
			return "", 0, workspaceaccess.ErrRunOver
		}
		return token, life, nil
	})
}

// issue answers the token sign makes for bot.
func (t *taskTools) issue(
	ctx context.Context, bot workspaceaccess.Bot, uid string,
	sign func(context.Context, toolproxy.Bot) (string, time.Duration, error),
) (access.Token, error) {
	if t.controller == nil {
		return access.Token{}, errors.New("the place serves no controller-mode tool")
	}
	token, life, err := sign(ctx, toolproxy.Bot{Namespace: bot.Namespace, Name: bot.Name, UID: uid})
	switch {
	case errors.Is(err, errBotPending):
		return access.Token{}, fmt.Errorf("%w: %w", workspaceaccess.ErrToolsNotKnown, err)
	case errors.Is(err, toolproxy.ErrOtherRun):
		return access.Token{}, fmt.Errorf("%w: %w", workspaceaccess.ErrOtherRun, err)
	case errors.Is(err, toolproxy.ErrNoWay):
		return access.Token{}, fmt.Errorf("%w: %w", bodytoken.ErrNoWay, err)
	case errors.Is(err, toolproxy.ErrTooManyWays):
		return access.Token{}, workspaceaccess.RetryError{Err: err, Wait: time.Minute}
	case err != nil:
		return access.Token{}, err
	}
	return access.Token{Token: token, ExpiresIn: int64(life / time.Second)}, nil
}

// AtWay implements bodytoken.Ways.
func (t *taskTools) AtWay(uid string) bool { return t.controller != nil && t.controller.AtWay(uid) }

// OpenWayToken implements bodytoken.Ways.
func (t *taskTools) OpenWayToken(
	ctx context.Context, bot workspaceaccess.Bot, uid, tool string,
) (access.Token, error) {
	return t.issue(ctx, bot, uid, func(ctx context.Context, bot toolproxy.Bot) (string, time.Duration, error) {
		return t.controller.IssueOpen(ctx, bot, tool)
	})
}

// RunOf is the run the Bot of uid is at, by its open ways, and false where it cannot be told, as after a run that
// was ended here and whose processes may go on. With no controller-mode tool served, no way names a run.
func (t *taskTools) RunOf(uid string) (string, bool) {
	if t == nil || t.controller == nil {
		return "", true
	}
	run, ok := t.controller.RunOf(uid)
	return run, ok && !t.runs.Left(uid)
}

// EndWay implements workspaceaccess.ControllerIssuer.
func (t *taskTools) EndWay(uid, way string) {
	if t.controller != nil {
		t.controller.EndWay(uid, way)
		t.runs.ProcessEnded(uid)
	}
	t.discard(uid)
}

// EndWays implements workspaceaccess.ControllerIssuer.
func (t *taskTools) EndWays(uid string) {
	if t.controller != nil {
		t.controller.EndWays(uid)
		t.runs.ProcessEnded(uid)
	}
	t.discard(uid)
}

// discard has the gateways drop the tokens of the Bot's run, whose way has ended by then, so that none asked
// for later is of it.
func (t *taskTools) discard(uid string) {
	if t.gateways != nil {
		t.gateways.Discard(uid)
	}
}

// newTaskTools returns the task tools, unbound, and has env's places answer them where address serves them.
func newTaskTools(address string, env *workspaceEnv) *taskTools {
	tasks := &taskTools{}
	if address != "" {
		env.controllers = tasks
	}
	return tasks
}

// relayOn gives tokens the relay's listener at address and what it serves, where the task tools are bound.
func (t *taskTools) relayOn(address string, tokens *bottoken.Config) error {
	if t.controller == nil {
		return nil
	}
	relay, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen for the tool proxy: %w", err)
	}
	tokens.RelayListener, tokens.Relayed = relay, t.relayed()
	return nil
}

// relayed serves the task tools at the path the tool proxy relays them by (interface 8's CTRL-4), and
// nothing else.
func (t *taskTools) relayed() http.Handler {
	socket := t.controller.Socket(bottasks.Tool)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != interface8.ControllerPath+bottasks.Tool {
			http.NotFound(w, r)
			return
		}
		at := r.Clone(r.Context())
		at.URL.Path, at.URL.RawPath = "/", ""
		socket.ServeHTTP(w, at)
	})
}

// taskClient reaches garam's task routes at its issuer identifier, which a public certificate or the
// configured root may serve, and follows no redirect, which would carry a bot's token where it pointed.
func taskClient(rootFile string) (*http.Client, error) {
	root, err := os.ReadFile(rootFile)
	if err != nil {
		return nil, fmt.Errorf("read the garam root file: %w", err)
	}
	roots, err := x509.SystemCertPool()
	if err != nil {
		return nil, fmt.Errorf("read the system's roots: %w", err)
	}
	if !roots.AppendCertsFromPEM(root) {
		return nil, fmt.Errorf("%s holds no PEM certificate", rootFile)
	}
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, errors.New("the default HTTP transport is not an *http.Transport")
	}
	transport := base.Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	return &http.Client{
		Timeout: requestTimeout, Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, nil
}
