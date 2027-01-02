package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// The labels of a Bot's attachment's workspace, where the provider keeps labels.
const (
	labelBot        = "bot.garam.sh/bot-name"
	labelBotUID     = hostworkspace.LabelBotUID
	labelHarness    = "bot.garam.sh/harness"
	labelAttachment = "bot.garam.sh/attachment"
)

// maxFilesBody bounds a write's body: 64 KiB of content in base64, and its paths and members.
const maxFilesBody = 4 * access.MaxContentBytes

// target is the workspace a caller's attachment names, and what it is made from.
type target struct {
	name     workspace.Name
	home     Home
	provider *WorkspaceProvider
}

func unsupported(reason string) error {
	return refuse(http.StatusUnprocessableEntity, access.CodeUnsupported, reason)
}

// targetOf resolves the caller's attachment to its workspace, named from the place, the Bot's
// identity and the attachment, or refuses one the server cannot serve (WS-1).
func (s *accessServer) targetOf(c caller) (target, error) {
	attachment, _ := c.bot.attachment(c.attachment)
	switch {
	case attachment.Template == nil:
		return target{}, unsupported("the daemon serves no Workspace by reference")
	case attachment.Template.Lifetime != declaration.LifetimeBot:
		return target{}, unsupported("the daemon serves the Bot lifetime alone")
	}
	home, ok := c.place.Home(c.name, c.attachment)
	if !ok {
		return target{}, unsupported(noClass(home.Class))
	}
	provider, ok := s.providers[home.Provider]
	if !ok {
		return target{}, unsupported(fmt.Sprintf("the daemon runs no %q provider", home.Provider))
	}
	return target{
		name: workspaceName(c.place.Place().ID, c.name, c.bot.UID, c.attachment, provider.Isolated != nil && !c.bot.Egress),
		home: home, provider: provider,
	}, nil
}

// workspaceName is the name the daemon gives the workspace of a Bot's attachment, from the place, the
// Bot's identity and the attachment (WS-1). isolated names the one of the provider with no network.
func workspaceName(placeID, bot, uid, attachment string, isolated bool) workspace.Name {
	sum := sha256.Sum256([]byte(placeID + "/" + bot + "/" + uid + "/" + attachment))
	prefix := namePrefix
	if isolated {
		prefix = isolatedNamePrefix
	}
	return workspace.Name(prefix + hex.EncodeToString(sum[:])[:40])
}

// acquire creates, starts or recovers the workspace, and answers its state (WS-1).
func (s *accessServer) acquire(w http.ResponseWriter, r *http.Request, c caller) error {
	if err := takesNoBody(r); err != nil {
		return err
	}
	c.place.WorkspaceAsked(c.name)
	t, err := s.targetOf(c)
	if err != nil {
		return err
	}
	image, ok := t.provider.Images[c.bot.Harness]
	if !ok {
		return unsupported(fmt.Sprintf("the %q provider has no image for the harness %q", t.provider.Name, c.bot.Harness))
	}
	if err := s.takeBot(c); err != nil {
		return err
	}
	ctx := r.Context()
	if t.provider.Isolated != nil {
		if err := s.takeOtherRoute(ctx, c, t); err != nil {
			return err
		}
	}
	s.dropAtOtherProviders(ctx, c, t)
	provider := t.provider.Provider
	caps, err := provider.Capabilities(ctx)
	if err != nil {
		return fmt.Errorf("read the provider's capabilities: %w", err)
	}
	spec, refused := s.specOf(c, t, image, caps)
	differs := false
	if refused == nil {
		if differs, err = s.remakeHeld(ctx, t, &spec); err != nil {
			return err
		}
	}
	kept, err := s.keepWorking(ctx, c, t, spec, refused)
	if err != nil {
		return err
	}
	if kept != nil {
		return s.writeWorkspace(w, c, t, *kept)
	}
	if refused != nil {
		return refused
	}
	ws, _, err := provider.Create(ctx, t.name, spec)
	remade, egressMoved := false, false
	if err != nil && differs && errors.Is(err, workspace.ErrConflict) {
		// The provider replaced nothing: a Machine's spec is fixed when it is made, and naru answers
		// every such Create with ErrConflict. Where the held data volume is the one spec asks for the
		// conflict is another workload alone, and the workspace is deleted and made again, its data
		// going with it; a data volume that differs is left to dataConflict, which answers it
		// unsupported without deleting anything (ADR 0091).
		held, getErr := provider.Get(ctx, t.name)
		if getErr == nil && workspace.DataDifference(held.Spec, spec) == "" {
			if err = provider.Delete(ctx, t.name); err != nil {
				return providerError(err)
			}
			t.provider.forget(t.name)
			if len(spec.SocketDirs) > 0 && !slices.Equal(held.Spec.SocketDirs, spec.SocketDirs) {
				s.log.Warn("a workspace made without the tool socket directory is made again, and its data is deleted",
					"bot", c.name, "workspace", t.name, "provider", t.provider.Name)
			}
			ws, _, err = provider.Create(ctx, t.name, spec)
			remade, egressMoved = true, !sameEgress(held.Spec.Egress, spec.Egress)
		}
	}
	if spec.HomeOf != "" && errors.Is(err, workspace.ErrNotFound) {
		return waiting("the bot it works for has no workspace yet")
	}
	if err != nil {
		return dataConflict(ctx, provider, t.name, spec, err)
	}
	if remade && egressMoved {
		c.place.SetEgressRemade(c.name)
	}
	switch {
	case ws.Status.StoppedByPlace() && c.bot.WorkspaceStart.After(ws.Status.StoppedAt):
		// Someone answerable for the Bot asked after the stop that it run again: the start clears the
		// stop, so the word is acted on once (interface 1 START-1, WS-1).
		ws, err = provider.Start(ctx, t.name)
	case ws.Status.StoppedByPlace():
		// Its place stopped it on its own: answered stopped with the place's reason, never started
		// again here, which would undo the stop (interface 3 LIFE-6, WS-1).
	case ws.Status.Phase == workspace.PhaseStopped:
		ws, err = provider.Start(ctx, t.name)
	case ws.Status.Phase == workspace.PhaseFailed:
		// Its workload is made again and its data volume kept, as a stop and a start do.
		if _, err = provider.Stop(ctx, t.name, 0); err == nil {
			ws, err = provider.Start(ctx, t.name)
		}
	}
	if err != nil {
		return providerError(err)
	}
	// The run before is over by now, and the host is answered of this one only after.
	if err := s.keepTaskEnd(c, t); err != nil {
		return err
	}
	return s.writeWorkspace(w, c, t, ws)
}

// specOf is the workspace the Bot now declares, or why it has none yet, with what was learned before that.
func (s *accessServer) specOf(c caller, t target, image string, caps workspace.Capabilities) (workspace.Spec, error) {
	if c.bot.IsolationRefused {
		return workspace.Spec{}, waiting("this computer fetches engines and runs no bot with its isolation off: turn the bot's isolation on")
	}
	unisolated := c.bot.Unisolated && t.provider.Unisolates
	if unisolated {
		// Its network is the PC's, so no rule is written and none is waited for.
		caps.Egress, caps.PublicNetwork = false, false
	}
	spec := workspace.Spec{
		Image: image,
		Resources: workspace.Resources{
			CPU:         uint32(max(0, (t.home.Resources.CPU.MilliValue()+999)/1000)), //nolint:gosec // a workspace's CPUs fit
			MemoryBytes: bytesOf(t.home.Resources.Memory),
			DiskBytes:   bytesOf(t.home.Resources.Disk),
		},
		Ports: []uint16{agent.Port},
	}
	if c.bot.Shares != nil {
		if err := shareHome(c, t, caps, &spec); err != nil {
			return spec, err
		}
	}
	if caps.Labels {
		spec.Labels = map[string]string{labelBot: c.name, labelBotUID: c.bot.UID, labelAttachment: c.attachment}
		// claude-code's workspaces keep the spec they had before the other harnesses, so a provider
		// that picks its adapter by harness reads the label of the others alone.
		if c.bot.Harness != "claude-code" {
			spec.Labels[labelHarness] = c.bot.Harness
		}
		if c.bot.Confined {
			spec.Labels[hostworkspace.LabelConfined] = "true"
		}
		if c.bot.Worker {
			spec.Labels[hostworkspace.LabelWorker] = "true"
		}
		if unisolated {
			spec.Labels[hostworkspace.LabelUnisolated] = "true"
		}
		if _, ok := replacerOf(t.provider.Provider, t.name); ok {
			for _, host := range c.bot.EgressHosts {
				spec.Labels[hostLabel(host)] = "true"
			}
		}
		account, err := s.loginAccount(c, t)
		if err != nil {
			return spec, err
		}
		if account != "" {
			spec.Labels[hostworkspace.LabelAccount] = account
		}
		if t.provider.Logins != nil {
			if enginesOwnModel(c.bot.Harness, c.bot.Model) {
				spec.Labels[hostworkspace.LabelEngineHosts] = "true"
			}
			if why := t.provider.Logins.Ready(t.name, c.name, c.bot.Harness, account); why != "" {
				return spec, waiting(why)
			}
		}
	}
	if s.tools != nil && caps.Sockets {
		// Every workspace binds its directory, so an entry declared later is reached with no
		// workspace made again: SOCK-1 binds the directory as it stands.
		dir, err := s.tools.prepare(t.name)
		if err != nil {
			return spec, err
		}
		spec.SocketDirs = []workspace.SocketDir{dir}
	}
	// A claude-code bot signs in to Claude Code inside its Machine, which reaches Anthropic through the
	// provider's egress gateway with no secret of the daemon's bound to these hosts (bot ADR 0077).
	spec.GatewayHosts = gatewayHostsOf(c.bot, caps)
	if caps.Egress && c.bot.Egress {
		// The Bot's declared hosts are resolved to the prefixes the place's rule allows and written
		// as the workspace's egress (NET-1). A host that does not resolve waits: the daemon retries
		// it, and the condition says so. A Bot whose every declared host is outside the place's rule
		// acquires nothing: a workspace with no rule would have the whole place network, wider than
		// the Bot declared.
		rules, unresolved, err := c.place.EgressRules(c.name)
		switch {
		case err != nil:
			return spec, waiting("the daemon cannot resolve the bot's egress hosts: " + err.Error())
		case len(unresolved) > 0:
			return spec, waiting("the daemon cannot resolve every host the bot declares: " + strings.Join(unresolved, ", "))
		case len(rules) == 0:
			return spec, waiting("every host the bot declares is outside the place's network rule")
		}
		spec.Egress = rules
	}

	return spec, nil
}

// loginAccount is the engine account the Bot's workspace runs on (bot ADR 0070), empty for none. A Bot
// whose accounts all rest or were refused waits, and has no workspace until one resumes. Where the
// workspaces run on login folders a Bot on a model key has none (bot ADR 0109). Where they have no login at
// all, or none for its engine (bot ADR 0138), a Bot on no model key waits, so that none of its messages is
// lost to a run that cannot reach a model.
//
// A provider that has neither, such as the container one, is given no account: a Bot there signs in inside
// its workspace (LOGIN-11), which the place's accounts say nothing of.
func (s *accessServer) loginAccount(c caller, t target) (string, error) {
	if t.provider.Logins == nil && !t.provider.Loginless {
		c.place.LeaveEngineAccount(c.name)
		return "", nil
	}
	_, key, err := gatewayModel(c, t)
	if err != nil {
		var wait keyWait
		if errors.As(err, &wait) {
			return "", waiting(wait.Error())
		}
		s.log.Warn("a Bot's model keys could not be read", "bot", c.name, "error", err)
		return "", waiting("the bot's model keys cannot be read")
	}
	c.place.WorkspaceOnKey(c.name, key)
	if key {
		c.place.LeaveEngineAccount(c.name)
		return "", nil
	}
	if c.bot.APIKey {
		// It declares a key, so it is given no login in its place.
		c.place.LeaveEngineAccount(c.name)
		return "", waiting("the place holds no model key for the bot, which declares that it runs on one")
	}
	keyOnly := hostworkspace.Profiles[c.bot.Harness].KeyOnly()
	if t.provider.Loginless || keyOnly {
		c.place.LeaveEngineAccount(c.name)
		switch {
		case !needsLogin(c.bot.Harness, c.bot.Model, c.bot.Subscription):
			return "", nil
		case keyOnly:
			return "", waiting(noModel)
		default:
			return "", waiting(noLogin)
		}
	}
	account, err := c.place.EngineAccount(c.name)
	if errors.Is(err, ErrAuthExhausted) {
		return "", waiting(account.Message)
	}

	return account.ID, err
}

// noLogin is why a Bot waits whose workspace would have no login and no model key.
const noLogin = "the place keeps no login for the bot, and it was given no model key"

// noModel is noLogin of an engine that runs on a model key alone, whose Bot's model says which key.
const noModel = "the bot's engine runs on a model key alone: choose its model, and give it a model key of that model's provider"

// shareHome has spec ask for the data volume of the Bot the caller's works for (interface 3's SHARE-1),
// that of the attachment of the same name.
func shareHome(c caller, t target, caps workspace.Capabilities, spec *workspace.Spec) error {
	of := c.bot.Shares
	if !caps.SharedHome || of.Provider != t.provider.Name {
		return unsupported("no workspace of this place shares another bot's home")
	}
	if !slices.ContainsFunc(of.Attachments, func(a declaration.WorkspaceAttachment) bool { return a.Name == c.attachment }) {
		return unsupported("the bot it works for has no workspace " + c.attachment)
	}
	// A data volume is found at one of the two providers of a place, the one its Bot's egress picks.
	if t.provider.Isolated != nil && c.bot.Egress != of.Egress {
		return waiting("the bot declares permissions.egress where the one it works for does not, or the other way round: declare it as that one does")
	}
	spec.HomeOf = workspaceName(c.place.Place().ID, of.Name, of.UID, c.attachment, t.provider.Isolated != nil && !of.Egress)

	return nil
}

// remakeHeld judges the workspace the provider holds against the spec the Bot now declares and
// answers whether spec asks for a workspace that differs from the one held, touching nothing. The
// two differences it names are the ones a Bot cannot change in place:
//
//   - Its egress differs from spec's: the Bot's declared hosts changed.
//   - It does not bind the socket directory spec binds: it was made before an upgrade to the release
//     whose daemon binds one, or under another --tool-socket-dir, and its Bot needs the directory
//     at once (ADR 0063 decision 3).
//
// acquire replaces the held workspace on a difference with a Create, which keeps the data volume
// (interface 3 LIFE-7, ADR 0091); only a provider that refuses that replacement falls back to
// deleting and making again, and the data goes with it there.
//
// A workspace it finds the same keeps the socket directories it binds, so one made while the daemon
// served tool sockets is not replaced when it serves none, or by a provider that binds none.
func (s *accessServer) remakeHeld(ctx context.Context, t target, spec *workspace.Spec) (bool, error) {
	provider := t.provider.Provider
	held, err := provider.Get(ctx, t.name)
	if errors.Is(err, workspace.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, providerError(err)
	}
	egress := !sameEgress(held.Spec.Egress, spec.Egress)
	sockets := len(spec.SocketDirs) > 0 && !slices.Equal(held.Spec.SocketDirs, spec.SocketDirs)
	if !egress && !sockets {
		// In the order it has them, which the provider's comparison counts.
		spec.SocketDirs, spec.Egress = held.Spec.SocketDirs, held.Spec.Egress
		return false, nil
	}
	return true, nil
}

// dataConflict answers a Create the provider refused with ErrConflict because the workspace holds
// another data volume than the class now asks, as unsupported, naming the difference: the provider
// replaces any other difference keeping the data (interface 3 LIFE-7), and the daemon deletes no
// Bot's data to resize it. Any other error is answered as providerError answers it.
func dataConflict(ctx context.Context, provider workspace.Provider, name workspace.Name, spec workspace.Spec, err error) error {
	if errors.Is(err, workspace.ErrConflict) {
		if held, getErr := provider.Get(ctx, name); getErr == nil {
			if difference := workspace.DataDifference(held.Spec, spec); difference != "" {
				return unsupported("the workspace keeps its data, and " + difference)
			}
		}
	}
	return providerError(err)
}

// sameEgress reports whether two rule lists let the same through: a name server gives the addresses of a host
// in any order.
func sameEgress(a, b []workspace.EgressRule) bool {
	sorted := func(rules []workspace.EgressRule) []workspace.EgressRule {
		return slices.SortedFunc(slices.Values(rules), func(x, y workspace.EgressRule) int { return x.Prefix.Compare(y.Prefix) })
	}

	return slices.EqualFunc(sorted(a), sorted(b), func(x, y workspace.EgressRule) bool {
		return x.Prefix == y.Prefix && x.Protocol == y.Protocol && slices.Equal(x.Ports, y.Ports)
	})
}

func bytesOf(q resource.Quantity) uint64 {
	return uint64(max(0, q.Value())) //nolint:gosec // not negative
}

// read answers the workspace's state and takes nothing from the Bot's limit (WS-2).
func (s *accessServer) read(w http.ResponseWriter, r *http.Request, c caller) error {
	t, err := s.targetOf(c)
	if err != nil {
		return err
	}
	ws, err := t.provider.Provider.Get(r.Context(), t.name)
	if err != nil {
		return providerError(err)
	}
	return s.writeWorkspace(w, c, t, ws)
}

// writeWorkspace records ws in the place and answers it. The answer names the PC's egress gateway's
// LLM listener where the gateway puts in a model key for the Bot, and no model otherwise: the Bot's
// harness then reaches its model by the owner's login. It answers the Bot's
// controller-mode tools at the sockets it serves them at. It links no tool proxy, so it holds no view of
// a tool with a server: a Bot that declares one waits (WS-1).
func (s *accessServer) writeWorkspace(w http.ResponseWriter, c caller, t target, ws workspace.Workspace) error {
	phase, version := knownPhase(ws.Status.Phase), ""
	if provider, ok := replacerOf(t.provider.Provider, t.name); ok {
		version = provider.Version(t.name)
	}
	if err := c.place.PutWorkspace(v1alpha1.Workspace{
		Name: string(t.name), Provider: t.provider.Name, Class: t.home.Class, Phase: string(phase), Reason: ws.Status.Reason,
		For: v1alpha1.Ref{Kind: v1alpha1.KindBot, Name: c.name}, Version: version,
	}); err != nil {
		return err
	}
	tools, err := s.toolsOf(c, ws)
	if err != nil {
		return err
	}
	model, err := modelOf(c, t)
	if err != nil {
		return err
	}
	if phase == workspace.PhasePending {
		retryAfter(w, 0)
	}
	w.Header().Set("Cache-Control", "no-store")
	answer(w, http.StatusOK, access.Workspace{
		Attachment: c.attachment, Phase: phase, Reason: ws.Status.Reason, Model: model, Tools: tools,
		Services: servicesOf(c),
	})
	return nil
}

// toolsOf is the tools the Bot reaches in ws: its controller-mode entries, and the daemon's screen tools where it declares a target on, each at its socket, where the
// daemon serves tool sockets and ws binds their directory, and none otherwise, as tools the place
// holds unavailable (WS-1). They are in order of name, as the cluster's connector answers them, so a
// Bot's harness is given its MCP servers in the same order at a PC and at a cluster (bot ADR 0099
// decision 6). A Bot that declares a tool with a server waits: the daemon has no tool proxy, and so no
// view of which it holds available.
func (s *accessServer) toolsOf(c caller, ws workspace.Workspace) ([]access.Tool, error) {
	if c.bot.ServerTools {
		return nil, waiting("the place holds no view of the bot's tools")
	}
	if s.tools == nil || !s.tools.served(ws) || len(c.bot.ControllerTools) == 0 && (s.tools.screens == nil || len(c.bot.ScreenTargets) == 0) {
		return []access.Tool{}, nil
	}
	return s.tools.serve(c, ws.Name, slices.Sorted(slices.Values(c.bot.ControllerTools)))
}

func waiting(why string) error {
	r := refuse(http.StatusServiceUnavailable, access.CodeWaitingForGateway, why)
	r.retry = time.Second
	return r
}

// knownPhase is phase where interface 3 names it, and unknown where it does not (interface 3 VER-2).
func knownPhase(phase workspace.Phase) workspace.Phase {
	switch phase {
	case workspace.PhasePending, workspace.PhaseRunning, workspace.PhaseStopping, workspace.PhaseStopped, workspace.PhaseFailed:
		return phase
	default:
		return workspace.PhaseUnknown
	}
}

// providerError is interface 3's error as interface 7 answers it.
func providerError(err error) error {
	switch {
	case errors.Is(err, workspace.ErrNotFound):
		return refuse(http.StatusNotFound, access.CodeNotFound, "the workspace is not acquired")
	case errors.Is(err, workspace.ErrDeleting):
		r := refuse(http.StatusConflict, access.CodeDeleting, "the workspace is being deleted")
		r.retry = time.Second
		return r
	case errors.Is(err, workspace.ErrNotRunning):
		return refuse(http.StatusConflict, access.CodeNotRunning, "the workspace does not run")
	case errors.Is(err, workspace.ErrInvalid), errors.Is(err, workspace.ErrUnsupported):
		return unsupported(err.Error())
	}
	// ErrConflict among them: the server's names are its own, so a conflict is the server's to cure.
	return err
}

// files writes the body's files, in order, under the token directory, through interface 3's
// WriteFile, which follows no link (FILE-1).
func (s *accessServer) files(w http.ResponseWriter, r *http.Request, c caller) error {
	tooLarge := refuse(http.StatusRequestEntityTooLarge, access.CodeInvalid, "a write carries 64 KiB of content at most")
	var body access.Files
	err := decodeWhole(http.MaxBytesReader(w, r.Body, maxFilesBody), &body)
	switch _, over := errors.AsType[*http.MaxBytesError](err); {
	case over:
		return tooLarge
	case err != nil:
		return refuse(http.StatusBadRequest, access.CodeInvalid, "the body is not Files")
	case len(body.Files) == 0 || len(body.Files) > access.MaxFiles:
		return refuse(http.StatusBadRequest, access.CodeInvalid, fmt.Sprintf("a write carries 1 to %d files", access.MaxFiles))
	}
	size := 0
	for _, f := range body.Files {
		if err := access.CheckTokenPath(f.Path); err != nil {
			return refuse(http.StatusBadRequest, access.CodeInvalid, err.Error())
		}
		size += len(f.Content)
	}
	if size > access.MaxContentBytes {
		return tooLarge
	}
	t, err := s.targetOf(c)
	if err != nil {
		return err
	}
	if err := s.takeBot(c); err != nil {
		return err
	}
	ctx := r.Context()
	if err := s.running(ctx, t); err != nil {
		return err
	}
	for _, f := range body.Files {
		err := t.provider.Provider.WriteFile(ctx, t.name, f.Path, f.Content)
		if err == nil {
			continue
		}
		failed := providerError(err)
		if errors.Is(err, workspace.ErrInvalid) {
			// The path passed CheckTokenPath, so the provider refused a link on it.
			failed = refuse(http.StatusBadRequest, access.CodeInvalid, "the path passes through a link")
		}
		if refused, ok := errors.AsType[*accessRefusal](failed); ok {
			refused.path = f.Path
			return refused
		}
		r := refuse(http.StatusServiceUnavailable, access.CodeTemporarilyUnavailable, "the server cannot answer now")
		r.path, r.cause = f.Path, err
		return r
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// running refuses a workspace that is not acquired or does not run.
func (s *accessServer) running(ctx context.Context, t target) error {
	ws, err := t.provider.Provider.Get(ctx, t.name)
	if err != nil {
		return providerError(err)
	}
	if ws.Status.Phase != workspace.PhaseRunning {
		return providerError(workspace.ErrNotRunning)
	}
	return nil
}

// tokens answers the session's tokens at a PC: a token of each controller-mode tool the workspace
// reaches, which the place issues itself (TOK-1, interface 8's CTRL-1), and, where the PC's egress
// gateway puts in a model key for the Bot, the key's placeholder as its model token; with none, no
// model token, since the harness reaches its model by the owner's own login. Elsewhere it answers
// waiting_for_gateway: the daemon has no model gateway to issue a model token.
func (s *accessServer) tokens(w http.ResponseWriter, r *http.Request, c caller) error {
	var body access.TokensRequest
	if err := optionalBody(http.MaxBytesReader(w, r.Body, maxFilesBody), &body); err != nil {
		return refuse(http.StatusBadRequest, access.CodeInvalid, "the body is not what the call takes")
	}
	// No tool of the daemon's is federated, so no subject is one it takes.
	if len(body.Subjects) > 0 {
		return refuse(http.StatusBadRequest, access.CodeInvalid, "the call takes no subject for these tools")
	}
	t, err := s.targetOf(c)
	if err != nil {
		return err
	}
	if c.place.Place().Kind != v1alpha1.PlacePC {
		// Nothing here reaches an issuer, so the call takes nothing from the Bot's limit (LIMIT-1).
		if err := s.spentBot(c); err != nil {
			return err
		}
		if _, err := t.provider.Provider.Get(r.Context(), t.name); err != nil {
			return providerError(err)
		}
		return waiting("the place has no issuer of session tokens")
	}
	ws, err := t.provider.Provider.Get(r.Context(), t.name)
	if err != nil {
		return providerError(err)
	}
	tools, err := s.toolsOf(c, ws)
	if err != nil {
		return err
	}
	if err := s.takeBot(c); err != nil {
		return err
	}
	tokens := access.SessionTokens{Tools: map[string]access.Token{}}
	model, ok, err := gatewayModel(c, t)
	if err != nil {
		return err
	}
	if ok {
		tokens.Model = access.Token{Token: model.Placeholder, ExpiresIn: modelKeyLife}
	}
	for _, tool := range tools {
		if tool.Name == ScreenEntry {
			// The screen socket is the Bot's own, as its directory is, and admits no token; the harness's
			// proxy sends one all the same, so it is given one that names nothing.
			tokens.Tools[tool.Name] = access.Token{Token: "screen-socket", ExpiresIn: int64(time.Hour / time.Second)}
			continue
		}
		token, err := s.tools.issue(r.Context(), c, tool.Name)
		if err != nil {
			return err
		}
		tokens.Tools[tool.Name] = token
	}
	w.Header().Set("Cache-Control", "no-store")
	answer(w, http.StatusOK, tokens)
	return nil
}

// servicesOf is the placeholder of each service the Bot declares: the connection of its name, which the
// desktop's egress gateway replaces with the token its broker obtains for the Bot where the connection's
// allow list grants it (garam ADR 0346, bot ADR 0108). A declared service is answered whether or not a
// connection grants the Bot, since the desktop's allow list is the gateway's to read: an ungranted Bot's
// request reaches codehub with the placeholder and is refused there by the connection's refusal.
func servicesOf(c caller) map[string]string {
	if len(c.bot.Services) == 0 {
		return nil
	}
	services := make(map[string]string, len(c.bot.Services))
	for _, name := range c.bot.Services {
		services[name] = "{{connection:" + name + "}}"
	}
	return services
}
