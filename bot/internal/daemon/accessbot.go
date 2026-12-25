package daemon

import (
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

// AccessBot is what interface 7's server reads of a Bot.
type AccessBot struct {
	// UID is the Bot's identity: one made again under its name has another.
	UID     string
	Harness string
	// Model names the model the Bot's harness runs, as its declaration states it. opencode's names
	// the provider it reaches its model at, provider/model (MODEL-1), which the gateway's model keys
	// are picked by.
	Model       string
	Attachments []declaration.WorkspaceAttachment
	// Egress reports whether the Bot declares any of permissions.egress.
	Egress bool
	// EgressHosts are the hosts it declares there, in order and each once.
	EgressHosts []string
	// ServerTools reports whether the Bot declares a tools entry with a server, which the daemon has
	// no tool proxy for, and ControllerTools names its controller-mode entries, which it serves at sockets.
	ServerTools     bool
	ControllerTools []string
	// Services names the services the Bot declares, which the desktop's egress gateway reaches by the
	// connection of each name (bot ADR 0108).
	Services []string
	// ScreenTargets are the Bot's screen targets that are on and that the daemon runs: the browser's,
	// as the declaration stands now, narrowed as the desktop narrowed it.
	ScreenTargets []declaration.ScreenTarget
	// Forbidden names the connectors whose tool calls an organization's decision forbids the Bot, as
	// its declaration's ForbidAnnotation lists them.
	Forbidden []string
	// Task is the identifier of the task the Bot has in hand, and empty where it has none.
	Task string
	// Message is the message that task handles, which names the task to every host that runs it, and is empty
	// where its host named none.
	Message string
	// Resting reports whether the Bot's host runs it with no task in hand.
	Resting bool
	// AuthKind is how the Bot reaches its model (OBJ-9): v1alpha1.AuthKindSubscription where it does or
	// may on a login, and AuthKindAPIKey, a model key or the model gateway, where it does not.
	AuthKind string
	// Subscription reports whether the Bot declares that it reaches its model by a login of an
	// account the person signed in, so that no model key is given it.
	Subscription bool
	// APIKey reports whether the Bot declares that it reaches its model by an API key.
	APIKey bool
	// SandboxRequired reports whether the Bot runs in no workspace without a sandbox (OBJ-10).
	SandboxRequired bool
	// Confined is the Bot's spec.agent.confined (interface 1's CONF-1).
	Confined bool
	// WorkspaceStart is when someone answerable for the Bot last asked that a workspace its place
	// stopped on its own run again, and zero where nobody did (interface 1 START-1).
	WorkspaceStart time.Time
}

func (b AccessBot) attachment(name string) (declaration.WorkspaceAttachment, bool) {
	i := slices.IndexFunc(b.Attachments, func(a declaration.WorkspaceAttachment) bool { return a.Name == name })
	if i < 0 {
		return declaration.WorkspaceAttachment{}, false
	}
	return b.Attachments[i], true
}

// sandboxRequired reports whether the declaration keeps the Bot out of a workspace with no sandbox. A
// value nobody defined keeps it out too.
func sandboxRequired(bot *declaration.Bot) bool {
	value, ok := bot.Annotations[v1alpha1.SandboxAnnotation]

	return bot.Spec.Agent.Confined || ok && value != "false"
}

func (s *service) AccessBot(name string) (AccessBot, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.assignedLocked(name) {
		return AccessBot{}, false, nil
	}
	bot, ok := s.objects[v1alpha1.KindBot+"/"+name].value.(*declaration.Bot)
	if !ok {
		return AccessBot{}, false, nil
	}
	uid, held := s.botUIDs[name]
	if !held {
		uid = newUUID()
		s.botUIDs[name] = uid
		if bot.Spec.Agent.Confined {
			s.botConfined[name] = true
		}
		if err := s.saveLocked(); err != nil {
			s.forgetUIDLocked(name)
			return AccessBot{}, false, err
		}
	}
	answer := AccessBot{
		UID: uid, Harness: bot.Spec.Agent.Harness, Model: bot.Spec.Agent.Model,
		Attachments: slices.Clone(bot.Spec.Workspaces),
		Egress:      len(bot.Spec.Permissions.Egress) > 0, AuthKind: s.authKindLocked(bot),
		Subscription: bot.Spec.Agent.Auth == declaration.AuthSubscription, APIKey: bot.Spec.Agent.Auth == declaration.AuthAPIKey,
		SandboxRequired: sandboxRequired(bot), Confined: bot.Spec.Agent.Confined,
		EgressHosts: slices.Compact(slices.Sorted(slices.Values(egressHosts(bot.Spec.Permissions.Egress)))),
	}
	for _, c := range strings.Split(bot.Annotations[ForbidAnnotation], ",") {
		if c = strings.TrimSpace(c); c != "" {
			answer.Forbidden = append(answer.Forbidden, c)
		}
	}
	if a := s.activity[name]; a.busy() {
		answer.Task, answer.Message = a.currentID, a.message()
	}
	answer.Resting = s.reports[name].body.Available && !s.activity[name].busy() && !s.goesOnUnreportedLocked(name)
	if bot.Spec.WorkspaceStart != nil {
		answer.WorkspaceStart = bot.Spec.WorkspaceStart.Time
	}
	for _, t := range bot.Spec.ScreenTargets {
		if t.Enabled && t.Kind == declaration.ScreenBrowser {
			answer.ScreenTargets = append(answer.ScreenTargets, t)
		}
	}
	for _, svc := range bot.Spec.Permissions.Services {
		answer.Services = append(answer.Services, svc.Name)
	}
	for _, t := range bot.Spec.Permissions.Tools {
		if t.Server == "" {
			answer.ControllerTools = append(answer.ControllerTools, t.Name)
		} else {
			answer.ServerTools = true
		}
	}
	return answer, true, nil
}

func (s *service) WorkspaceClass(name string) (declaration.WorkspaceClassSpec, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.objects[v1alpha1.KindWorkspaceClass+"/"+name]
	if !ok {
		return declaration.WorkspaceClassSpec{}, false
	}
	class, ok := o.value.(*declaration.WorkspaceClass)
	if !ok {
		return declaration.WorkspaceClassSpec{}, false
	}
	return class.Spec, true
}

func (s *service) SetProvider(provider v1alpha1.Provider) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if held, ok := s.providers[provider.Name]; !ok || held != provider {
		s.providers[provider.Name] = provider
		s.changed(v1alpha1.ChangePlace, v1alpha1.ChangePlace)
	}
}

func (s *service) KeepsWorkspace(name, uid string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stops[name] == stopDone {
		return false
	}
	_, held := s.objects[v1alpha1.KindBot+"/"+name]

	return s.unread || held && s.botUIDs[name] == uid
}
