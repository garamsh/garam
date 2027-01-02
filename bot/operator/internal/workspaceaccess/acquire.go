package workspaceaccess

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	interface8 "github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/enginechange"
)

// target is the workspace a caller's attachment names, and where it is made.
type target struct {
	name     workspace.Name
	provider string
	place    Place
	// asked are the resources the Bot asks, each 0 where it asks none.
	asked workspace.Resources
}

// targetOf resolves the caller's attachment to its workspace, by the name the Bot's identity gives it, and
// the place it is at, or errUnsupported where the server cannot serve it (WS-1).
func (s *service) targetOf(ctx context.Context, c caller) (target, error) {
	if c.declared.NotFromGaram {
		return target{}, fmt.Errorf("%w: garam did not declare this Bot, and a cluster connected to garam serves "+
			"garam's Bots alone", errUnsupported)
	}
	attachment := c.declared.Attachments[c.attachment]
	if attachment.Unsupported != "" {
		return target{}, fmt.Errorf("%w: %s", errUnsupported, attachment.Unsupported)
	}
	name := workspaceName(s.cfg.Release, c.bot, c.declared.UID, c.attachment)
	provider, err := s.placeOf(ctx, c, name)
	if err != nil {
		return target{}, err
	}
	t := target{name: name, provider: provider, place: s.cfg.Places[provider], asked: attachment.Resources}
	if s.cfg.Engines.keeps(provider) {
		if err := s.cfg.Engines.Change.Called(ctx, engineCall(c, t)); err != nil {
			return target{}, fmt.Errorf("take note of the Bot's process: %w", waited(err))
		}
	}
	return t, nil
}

// placeOf is the provider of the caller's workspace name: the bodies' for one that runs on a body. A Bot that runs on
// one or declares it, and whose workspace is at a place without bodies, is refused, since its engine would never
// change (bot ADR 0153 decision 2).
func (s *service) placeOf(ctx context.Context, c caller, name workspace.Name) (string, error) {
	onBody := s.cfg.Engines != nil && c.declared.Harness == enginechange.Body
	if !onBody && c.wanted != enginechange.Body {
		return s.providerOf(ctx, name)
	}
	provider, held, err := s.heldAt(ctx, name)
	switch {
	case err != nil:
		return "", err
	case held && provider != s.cfg.Engines.Computers, !held && !onBody && s.cfg.Provider != s.cfg.Engines.Computers:
		return "", fmt.Errorf("%w: the harness %q runs beside a workspace of the place %s, and the Bot's is at %s",
			errUnsupported, enginechange.Body, s.cfg.Engines.Computers, provider)
	case onBody:
		return s.cfg.Engines.Bodies, nil
	}
	return provider, nil
}

// providerOf is the provider the workspace name is at: the installation's, and where that holds none,
// another that does, so a changed --workspace-provider reaches new workspaces alone and leaves no bot
// without its files (garam ADR 0442 decision 13).
func (s *service) providerOf(ctx context.Context, name workspace.Name) (string, error) {
	if len(s.cfg.Places) == 1 {
		return s.cfg.Provider, nil
	}
	provider, _, err := s.heldAt(ctx, name)
	return provider, err
}

// heldAt is the provider that holds the workspace name, and the installation's and false where none does.
func (s *service) heldAt(ctx context.Context, name workspace.Name) (string, bool, error) {
	providers := []string{s.cfg.Provider}
	for _, provider := range s.providers() {
		if provider != s.cfg.Provider {
			providers = append(providers, provider)
		}
	}
	for _, provider := range providers {
		_, err := s.cfg.Places[provider].Provider.Get(ctx, name)
		switch {
		case err == nil:
			return provider, true, nil
		case !errors.Is(err, workspace.ErrNotFound):
			return "", false, providerError(err)
		}
	}
	return s.cfg.Provider, false, nil
}

// resourcesOf are the resources the workspace at t is acquired with: what the Bot asks, and the
// installation's default for each it asks none of. A disk the Bot asks none of is the one the workspace
// has, so a changed default reaches new workspaces alone (garam ADR 0442 decision 13).
func (s *service) resourcesOf(ctx context.Context, t target) (workspace.Resources, error) {
	resources, defaults := t.asked, s.cfg.DefaultResources
	if resources.CPU == 0 {
		resources.CPU = defaults.CPU
	}
	if resources.MemoryBytes == 0 {
		resources.MemoryBytes = defaults.MemoryBytes
	}
	if resources.DiskBytes != 0 {
		return resources, nil
	}
	held, err := t.place.Provider.Get(ctx, t.name)
	switch {
	case errors.Is(err, workspace.ErrNotFound):
		resources.DiskBytes = defaults.DiskBytes
	case err != nil:
		return workspace.Resources{}, providerError(err)
	default:
		resources.DiskBytes = held.Spec.Resources.DiskBytes
	}
	return resources, nil
}

// acquire creates, starts or recovers the workspace, and answers its state (WS-1). A workspace its place
// stopped on its own stays stopped, unless its Bot's word to start it came after the stop.
func (s *service) acquire(w http.ResponseWriter, r *http.Request, c caller) error {
	if err := noBody(r); err != nil {
		return err
	}
	ctx := r.Context()
	t, err := s.targetOf(ctx, c)
	if err != nil {
		return err
	}
	if c.declared.Paused {
		return s.answerPaused(w, r, c, t)
	}
	image, ok := s.cfg.Images[c.declared.Harness]
	if !ok {
		return fmt.Errorf("%w: the connector has no image for the harness %q", errUnsupported, c.declared.Harness)
	}
	// The Bot's limit is taken before the first call that reaches the provider (LIMIT-1).
	if err := s.botLimits.take(c.declared.UID); err != nil {
		return err
	}
	// A workspace to be kept from the internet is closed before anything is read or written that may fail.
	if err := closeInternet(ctx, t, c.declared); err != nil {
		return providerError(err)
	}
	caps, err := t.place.Provider.Capabilities(ctx)
	if err != nil {
		return fmt.Errorf("read the %s provider's capabilities: %w", t.provider, err)
	}
	resources, err := s.resourcesOf(ctx, t)
	if err != nil {
		return err
	}
	spec := specOf(image, c.declared.Harness, resources, t.place, caps)
	if issuer := t.place.model(); caps.SecretBindings && issuer != nil {
		if spec.SecretBindings, _, err = modelRoutes(ctx, issuer, c.declared); err != nil {
			return fmt.Errorf("read the %s place's model routes: %w", t.provider, err)
		}
	}
	if caps.Labels {
		spec.Labels = labelsOf(s.cfg.Release, c.bot, c.declared.UID, c.attachment)
	}
	ws, fresh, err := t.place.Provider.Create(ctx, t.name, spec)
	if err != nil {
		return conflictError(ctx, t, spec, providerError(err))
	}
	// Whom it acts for is written at once, as the node agent binds the gateway's broker secrets only for
	// a Sandbox that names one, and reads the Sandbox again on its next pass (garam root ADR-0344).
	if err := s.givePrincipal(ctx, t, c.bot); err != nil {
		return providerError(err)
	}
	// What it may reach is no part of its spec, so a change of it never makes its workload again.
	if err := s.giveEgress(ctx, t, c.bot, c.declared); err != nil {
		return providerError(err)
	}
	// Its plugins are given before it starts, so a workspace started again comes up with its list; one
	// the place cannot take now is given again by the plugin pass (PLUG-1).
	if err := s.givePlugins(ctx, t, c.declared, fresh); err != nil {
		s.cfg.Log.Warn("the workspace's plugins are not given yet", "namespace", c.bot.Namespace, "bot", c.bot.Name,
			"attachment", c.attachment, "error", err)
	}
	switch {
	case ws.Status.StoppedByPlace() && c.declared.WorkspaceStart.After(ws.Status.StoppedAt):
		// Someone answerable for the Bot asked after the stop that it run again: the start clears the
		// stop, so the word is acted on once (interface 1 START-1, WS-1).
		ws, err = t.place.Provider.Start(ctx, t.name)
	case ws.Status.StoppedByPlace():
		// Its place stopped it, as a Machine over its egress tries is: it is answered stopped with the
		// place's reason, and not started again, which would undo the stop (interface 3 LIFE-6, WS-1).
	case ws.Status.Phase == workspace.PhaseStopped:
		ws, err = t.place.Provider.Start(ctx, t.name)
	case ws.Status.Phase == workspace.PhaseFailed:
		// Its workload is made again and its data volume kept, as a stop and a start do.
		if _, err = t.place.Provider.Stop(ctx, t.name, 0); err == nil {
			ws, err = t.place.Provider.Start(ctx, t.name)
		}
	}
	if err != nil {
		return providerError(err)
	}
	return s.writeWorkspace(w, r, c, t, ws)
}

// givePrincipal writes on the workspace whom it acts for, where its place names one.
func (s *service) givePrincipal(ctx context.Context, t target, bot Bot) error {
	if t.place.Principals == nil || s.cfg.Principal == nil {
		return nil
	}
	return t.place.Principals.SetPrincipal(ctx, t.name, s.cfg.Principal(bot))
}

// read answers the workspace's state and takes nothing from the Bot's limit (WS-2).
func (s *service) read(w http.ResponseWriter, r *http.Request, c caller) error {
	ctx := r.Context()
	t, err := s.targetOf(ctx, c)
	if err != nil {
		return err
	}
	ws, err := t.place.Provider.Get(ctx, t.name)
	if err != nil {
		return providerError(err)
	}
	return s.writeWorkspace(w, r, c, t, ws)
}

// writeWorkspace answers ws as interface 7's Workspace, with Retry-After while it is pending (WS-3), the
// egress gateway's listener as the place's model, at the path of the Bot's model route where the place
// takes one now, and the tool proxy's trust where a tool is answered (TRUST-1). Until the place holds a
// view of the Bot's tools it answers none, but waits, so a client that reads it once does not run
// without them.
func (s *service) writeWorkspace(w http.ResponseWriter, r *http.Request, c caller, t target, ws workspace.Workspace) error {
	model := access.Model{BaseURL: t.place.ModelURL}
	if issuer := t.place.model(); issuer != nil {
		_, route, err := modelRoutes(r.Context(), issuer, c.declared)
		if err != nil {
			return fmt.Errorf("read the %s place's model routes: %w", t.provider, err)
		}
		if route != "" {
			model.BaseURL = routeURL(t.place.ModelURL, route)
		}
	}
	// The services are the ones the workspace may use now, so the answer names what its gateway really
	// substitutes (bot ADR 0108).
	services, err := connected(r.Context(), t, c.declared)
	if err != nil {
		return err
	}
	held, err := s.toolsOf(r.Context(), c, t)
	if err != nil {
		return err // with ErrToolsNotKnown, 503 waiting_for_gateway with Retry-After, as TOK-1 answers it
	}
	if err := s.withWay(held); err != nil {
		return err
	}
	trust := ""
	if t.place.Tools != nil && len(held) > 0 {
		if trust, err = toolTrust(r.Context(), t.place.Tools); err != nil {
			if s.cfg.Engines != nil {
				return waitFor(err.Error())
			}
			// A Bot that declares no tool is answered the place's own alone, which it goes without rather
			// than without its workspace.
			if len(c.declared.Tools) > 0 {
				return err
			}
			s.cfg.Log.Warn("the Bot goes without the place's tools for now", "namespace", c.bot.Namespace,
				"bot", c.bot.Name, "error", err)
			held = nil
		}
	}
	tools := make([]access.Tool, 0, len(held))
	for _, tool := range held {
		answered := access.Tool{Name: tool.Name, URL: toolURL(t.place, tool), Trust: trust, Way: tool.Controller}
		if tool.Audience != "" {
			answered.Federated = &access.Federated{Audience: tool.Audience}
		}
		tools = append(tools, answered)
	}
	if ws.Status.Phase == workspace.PhasePending {
		retry(w, 0)
	}
	var identity *access.Identity
	if s.cfg.Identity != nil {
		identity = s.cfg.Identity(c.bot)
	}
	writeJSON(w, http.StatusOK, access.Workspace{
		Identity: identity, Attachment: c.attachment, Phase: knownPhase(ws.Status.Phase), Reason: ws.Status.Reason, Model: model, Tools: tools, Services: services,
	})
	return nil
}

// toolTrust is the tool proxy's trust, where TRUST-1 takes it.
func toolTrust(ctx context.Context, issuer ToolIssuer) (string, error) {
	trust, err := issuer.ToolTrust(ctx)
	if err != nil {
		return "", fmt.Errorf("read the tool proxy's trust: %w", err)
	}
	if err := access.CheckTrust(trust); err != nil {
		return "", fmt.Errorf("the tool proxy's trust is not one TRUST-1 takes: %w", err)
	}
	return trust, nil
}

// routeURL is the egress gateway's LLM listener's path for route, below listener: the one path at which
// the gateway puts the route's key in (mvmd ADR 0175 item 4).
func routeURL(listener, route string) string {
	return strings.TrimRight(listener, "/") + "/llm/" + route + "/"
}

// knownPhase is phase where interface 3 names it, and unknown where it does not: a provider of a later
// release may answer a phase this one cannot read (interface 3 VER-2).
func knownPhase(phase workspace.Phase) workspace.Phase {
	switch phase {
	case workspace.PhasePending, workspace.PhaseRunning, workspace.PhaseStopping, workspace.PhaseStopped, workspace.PhaseFailed:
		return phase
	default:
		return workspace.PhaseUnknown
	}
}

// conflictError answers a Create the provider refused with ErrConflict because the workspace holds
// another data volume than the Bot now asks, as unsupported, naming the difference: the provider
// replaces any other difference keeping the data (interface 3 LIFE-7), and keeping the data is not
// the connector's to give up, so the Bot shows why until it asks the volume again or the
// workspace is deleted. err is any other error, answered as it is.
func conflictError(ctx context.Context, t target, spec workspace.Spec, err error) error {
	if !errors.Is(err, workspace.ErrConflict) {
		return err
	}
	held, getErr := t.place.Provider.Get(ctx, t.name)
	if getErr != nil {
		return err
	}
	if difference := workspace.DataDifference(held.Spec, spec); difference != "" {
		return fmt.Errorf("%w: the workspace keeps its data, and %s", errUnsupported, difference)
	}
	return err
}

// providerError is interface 3's error as interface 7 answers it (README §Answers and refusals).
func providerError(err error) error {
	switch {
	case errors.Is(err, workspace.ErrNotFound):
		return fmt.Errorf("%w: the workspace is not acquired", errNotFound)
	case errors.Is(err, workspace.ErrDeleting):
		return fmt.Errorf("%w: %w", errDeleting, err)
	case errors.Is(err, workspace.ErrNotRunning):
		return fmt.Errorf("%w: %w", errNotRunning, err)
	case errors.Is(err, workspace.ErrInvalid), errors.Is(err, workspace.ErrUnsupported):
		return fmt.Errorf("%w: %w", errUnsupported, err)
	case errors.Is(err, workspace.ErrMachineLimit):
		return fmt.Errorf("%w: %w", errMachineLimit, err)
	}
	// ErrConflict among them: the server's names are its own, so a conflict is the server's to cure.
	return err
}

// toolURL is the address of tool at place's tool proxy.
func toolURL(place Place, tool PlaceTool) string {
	path := interface8.ToolsPath
	if tool.Controller {
		path = interface8.ControllerPath
	}

	return strings.TrimRight(place.ToolProxyURL, "/") + path + tool.Name
}
