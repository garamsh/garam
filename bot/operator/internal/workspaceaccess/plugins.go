package workspaceaccess

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/sandboxworkspace"
)

// defaultPluginsEvery is how often the Bots' plugin lists are written to their workspaces and their
// states read back.
const defaultPluginsEvery = 15 * time.Second

// PluginHost is a place's provider that carries plugins on its workspaces: the agent-sandbox provider
// on mvmd (bot ADR 0098). A place without one carries none, and a Bot's plugins are not given there
// (PLUG-1).
type PluginHost interface {
	// SetPlugins writes the whole list the workspace wants.
	SetPlugins(ctx context.Context, name workspace.Name, plugins []sandboxworkspace.Plugin) error
	// Plugins reads the list, each plugin's state, and the restart's word as asked and acted on.
	Plugins(ctx context.Context, name workspace.Name) (sandboxworkspace.Plugins, error)
	// RequestRestart asks the workspace to restart once for value, keeping its data.
	RequestRestart(ctx context.Context, name workspace.Name, value string) error
	// AdoptRestart gives a workspace just made the word as already served, so it does not restart.
	AdoptRestart(ctx context.Context, name workspace.Name, value string) error
}

// PluginReport is what the place reads of one Bot's plugins across its workspaces.
type PluginReport struct {
	// Plugins are each plugin's state in each workspace, by attachment and then name.
	Plugins []botv1.PluginStatus
	// RestartObserved is the Bot's workspaceRestart once every workspace restarted for it, and zero
	// before.
	RestartObserved time.Time
	// Services says whether the place reaches each service the Bot declares, and is nil where the Bot
	// declares none or no workspace of it was read (STA-3).
	Services *ServicesReport
}

// ServicesReport is the Bot's ServicesAvailable condition as the place read it: the declared services
// that some workspace of the Bot holds no binding for, and why (STA-3).
type ServicesReport struct {
	// Unavailable are the services with no binding, in the order the Bot declares them. Empty, every
	// declared service is reached.
	Unavailable []string
	// Reason is botv1.ReasonNoRoute or botv1.ReasonRoutesUnreadable where Unavailable is not empty.
	Reason string
}

// PluginStatusWriter writes what the place read of a Bot's plugins to its status (PLUG-2). A writer
// writes only where the status differs, so an unchanged report does not change the Bot.
type PluginStatusWriter interface {
	WritePlugins(ctx context.Context, bot Bot, uid string, report PluginReport) error
}

// pluginsOf is the Bot's declared plugin list as the place's annotation takes it, the entries that are
// off included, so the place takes them off (PLUG-1).
func pluginsOf(declared []botv1.Plugin) []sandboxworkspace.Plugin {
	plugins := make([]sandboxworkspace.Plugin, 0, len(declared))
	for _, p := range declared {
		plugins = append(plugins, sandboxworkspace.Plugin{
			Name: p.Name, Ref: p.Ref, Options: maps.Clone(p.Options), Enabled: p.Enabled,
		})
	}
	return plugins
}

// restartValue is the restart's word the place is given for the Bot's workspaceRestart, and empty
// where nobody asked for one.
func restartValue(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.UTC().Format(time.RFC3339)
}

// givePlugins writes the Bot's plugin list to its workspace at t, and its restart's word where someone
// answerable for it asked for one (PLUG-1, PLUG-3). A place that carries no plugins is given nothing.
//
// A workspace just made (fresh) takes the Bot's standing restart word as already served: it holds no
// state a restart would apply, and a request made before it existed is not one for it.
func (s *service) givePlugins(ctx context.Context, t target, declared Declared, fresh bool) error {
	host := t.place.plugins()
	if host == nil {
		return nil
	}
	if err := host.SetPlugins(ctx, t.name, pluginsOf(declared.Plugins)); err != nil {
		return err
	}
	if value := restartValue(declared.WorkspaceRestart); value != "" {
		if fresh {
			return host.AdoptRestart(ctx, t.name, value)
		}
		return host.RequestRestart(ctx, t.name, value)
	}
	return nil
}

// pluginBot is one Bot the plugin pass found workspaces of.
type pluginBot struct {
	bot      Bot
	uid      string
	declared Declared
	report   PluginReport
	// restarted is whether every workspace read so far acted on the Bot's restart word.
	restarted bool
	// missing are the declared services a workspace read so far holds no binding for.
	missing map[string]bool
	// unreadable is whether a place the Bot's workspace is in may not list its routes.
	unreadable bool
	read       bool
}

// syncPlugins gives every served Bot's workspaces their plugin list, then writes what the places
// answer of each plugin to the Bot's status. A Bot it cannot read, or a workspace it cannot write, is
// left for the next pass (PLUG-1, PLUG-2).
func (s *service) syncPlugins(ctx context.Context) {
	bots := map[string]*pluginBot{}
	for _, provider := range slices.Sorted(maps.Keys(s.cfg.Places)) {
		place := s.cfg.Places[provider]
		host := place.plugins()
		if host == nil {
			continue
		}
		all, err := place.Provider.List(ctx)
		if err != nil {
			s.cfg.Log.Warn("the plugin pass cannot list a provider's workspaces", "provider", provider, "error", err)
			continue
		}
		for _, ws := range all {
			o, ok := s.ownerOf(ws)
			if !ok || !s.stillServed(ctx, o.bot) {
				continue
			}
			found := s.pluginBotOf(ctx, bots, o)
			if found == nil {
				continue
			}
			log := s.cfg.Log.With("namespace", o.bot.Namespace, "bot", o.bot.Name, "attachment", o.attachment)
			t := target{name: ws.Name, provider: provider, place: place}
			if err := s.givePlugins(ctx, t, found.declared, false); err != nil {
				log.Warn("the plugin pass cannot give a workspace its plugins", "error", err)
			}
			read, err := host.Plugins(ctx, ws.Name)
			if err != nil {
				log.Warn("the plugin pass cannot read a workspace's plugins", "error", err)
				found.restarted = false
				continue
			}
			found.add(o.attachment, read)
			s.readServices(ctx, found, ws, place)
		}
	}
	if s.cfg.PluginStatus == nil {
		return
	}
	for _, key := range slices.Sorted(maps.Keys(bots)) {
		found := bots[key]
		slices.SortFunc(found.report.Plugins, func(a, b botv1.PluginStatus) int {
			if c := strings.Compare(a.Attachment, b.Attachment); c != 0 {
				return c
			}
			return strings.Compare(a.Name, b.Name)
		})
		found.report.Services = found.servicesReport()
		if found.restarted {
			found.report.RestartObserved = found.declared.WorkspaceRestart.UTC().Truncate(time.Second)
		}
		if err := s.cfg.PluginStatus.WritePlugins(ctx, found.bot, found.uid, found.report); err != nil {
			s.cfg.Log.Warn("the plugin pass cannot write a Bot's plugin states", "namespace", found.bot.Namespace,
				"bot", found.bot.Name, "error", err)
		}
	}
}

// pluginBotOf answers the Bot the owner names as it is declared now, read once a pass, and nil where
// it is gone, made again, or cannot be read.
func (s *service) pluginBotOf(ctx context.Context, bots map[string]*pluginBot, o owner) *pluginBot {
	key := o.bot.String() + "/" + o.uid
	if found, ok := bots[key]; ok {
		return found
	}
	declared, exists, err := s.cfg.Bots.Bot(ctx, o.bot)
	if err != nil || !exists || declared.UID != o.uid {
		return nil
	}
	found := &pluginBot{bot: o.bot, uid: o.uid, declared: declared, restarted: !declared.WorkspaceRestart.IsZero()}
	bots[key] = found
	return found
}

// add takes one workspace's plugins into the Bot's report.
func (b *pluginBot) add(attachment string, read sandboxworkspace.Plugins) {
	for _, state := range read.States {
		status := botv1.PluginStatus{
			Attachment: attachment, Name: state.Name, Digest: state.Digest, State: botv1.PluginState(state.State),
			Reason: state.Reason, Message: state.Message,
		}
		if !state.Since.IsZero() {
			status.Since = &metav1.Time{Time: state.Since}
		}
		b.report.Plugins = append(b.report.Plugins, status)
	}
	if read.RestartObserved != restartValue(b.declared.WorkspaceRestart) {
		b.restarted = false
	}
}

// readServices takes into the Bot's report which of its declared services the workspace holds a binding
// for. A service with none is unreached; where the place lists no route to bind it by, the report says
// the routes cannot be read instead of that no route exists (STA-3).
func (s *service) readServices(ctx context.Context, found *pluginBot, ws workspace.Workspace, place Place) {
	if len(found.declared.Services) == 0 {
		return
	}
	found.read = true
	for _, name := range found.declared.Services {
		if !slices.ContainsFunc(ws.Spec.SecretBindings, func(b workspace.SecretBinding) bool { return b.Secret == name }) {
			if found.missing == nil {
				found.missing = map[string]bool{}
			}
			found.missing[name] = true
		}
	}
	if len(found.missing) == 0 || found.unreadable {
		return
	}
	if issuer := place.services(); issuer != nil {
		_, err := issuer.ServiceRoutes(ctx, found.declared.Services)
		found.unreadable = errors.Is(err, ErrServicesUnreadable)
	}
}

// servicesReport is the Bot's ServicesAvailable condition from what its workspaces held, or nil where
// the Bot declares no service or none of its workspaces was read.
func (b *pluginBot) servicesReport() *ServicesReport {
	if !b.read {
		return nil
	}
	report := &ServicesReport{}
	for _, name := range b.declared.Services {
		if b.missing[name] {
			report.Unavailable = append(report.Unavailable, name)
		}
	}
	if len(report.Unavailable) > 0 {
		report.Reason = botv1.ReasonNoRoute
		if b.unreadable {
			report.Reason = botv1.ReasonRoutesUnreadable
		}
	}
	return report
}
