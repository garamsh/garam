package place

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/garamsh/garam/lib/errorx"
)

// StandardClass is the WorkspaceClass a bot of the app's forms works in
// until a form offers another size.
const StandardClass = "standard"

// standardProvider is the provider the PC's own place runs workspaces
// with, which the packaged `standard` class names: the host sandbox
// (garam ADR 0220).
const standardProvider = "host-sandbox"

// homeWorkspace is the name of the one workspace a form's bot has.
const homeWorkspace = "home"

// HubEntry is the garam-mode tools entry of the hub's tools, which
// every Bot the app writes declares (bot ADR 0063). bottool.Entry
// names the same entry.
const HubEntry = "hub"

// The work environment's image and runtime, which a bot's declaration
// cannot set (IMG-1) and a form shows and does not edit.
const (
	StandardImage      = "Standard image"
	RuntimeHostSandbox = "Host sandbox"
)

// deletePoll is how often a delete after the current task looks at the
// Bot to see whether the task has ended.
const deletePoll = 2 * time.Second

// ErrNoClass is a form's size naming a WorkspaceClass the place does
// not hold.
var ErrNoClass = errorx.New(errorx.KindInvalidArgument,
	"the place holds no WorkspaceClass of that name")

// ErrStartedMeanwhile is a Bot that was started again while it waited
// to stop for a change, which cancelled the stop and left it unchanged.
var ErrStartedMeanwhile = errorx.New(errorx.KindAborted,
	"the bot was started again while it waited for its task to end, so it was not changed")

// Definition is the part of a bot that says who it is and how it
// thinks (garam-bot#1450).
type Definition struct {
	Role string `json:"role"`
	// Soul is who the bot is and how it works, the text its owner
	// edits: the Bot's persona.soul (bot ADR 0074).
	Soul string `json:"soul"`
	// Instructions are the Bot's standing instructions; a bot the app
	// made holds the app's memory note there.
	Instructions string `json:"instructions"`
	Harness      string `json:"harness"`
	// Model is the model the harness runs, empty for its own default.
	Model string `json:"model"`
	// WorkerModel is the model each task runs on, empty for Model.
	WorkerModel string `json:"workerModel"`
}

// Apart reads a Definition the app wrote before a Bot had its own SOUL,
// whose Instructions are the SOUL followed by note, as the two apart.
// Any other Definition is returned as it is.
func (d Definition) Apart(note string) Definition {
	if d.Soul != "" {
		return d
	}
	if soul, ok := strings.CutSuffix(d.Instructions, "\n\n"+note); ok {
		d.Soul, d.Instructions = strings.TrimSpace(soul), note
	}
	return d
}

// Environment is the part of a bot that says where it works. Image and
// Runtime are read from the place and ignored on a write.
type Environment struct {
	// Internet is the hosts the bot may reach.
	Internet []string `json:"internet"`
	// Files is how long the bot's files last: Bot keeps them, Session
	// drops them with each task.
	Files declared.Lifetime `json:"files"`
	// Size is the WorkspaceClass the bot works in, empty for a bot that
	// names none.
	Size string `json:"size"`
	// Kind is where the work runs, read from the class: empty for a
	// class the app did not make. A bot that names no class has the one
	// the daemon answers its workspace is made in, and none before it
	// has a workspace.
	Kind    WorkspaceKind `json:"kind"`
	Image   string        `json:"image"`
	Runtime string        `json:"runtime"`
}

// Settings is what the New bot and Settings forms edit.
type Settings struct {
	Definition  Definition  `json:"definition"`
	Environment Environment `json:"environment"`
	// Screen is the browser target's settings entry. Nil on a write
	// leaves the Bot's screen targets as they are; on a read it is nil
	// where the Bot declares no browser target.
	Screen *ScreenSetting `json:"screen,omitempty"`
}

// Described is a Bot the place holds, with the whole of what a form
// edits. A list's Bot carries no spec, so a form reads this first.
type Described struct {
	Name string `json:"name"`
	Held
	Settings Settings `json:"settings"`
	Stopped  bool     `json:"stopped"`
	Stopping bool     `json:"stopping"`
	// Accounts are the engine accounts the Bot may use, by their ids,
	// empty for every one the place holds.
	Accounts []string `json:"accounts,omitempty"`
	// ScreenHosts is the hosts the owner declared for the Bot's screen
	// targets, each once, in the order the targets name them.
	ScreenHosts []string `json:"-"`
	object      v1alpha1.Bot
	// confinedReason is ConfinedReason's.
	confinedReason string
	// atWork says the Bot has a task in hand, or a subagent of one runs.
	atWork bool
}

// SwitchFacts is what the switch of a bot's isolation asks about it.
type SwitchFacts struct {
	// Identity is the daemon's for the Bot (OBJ-12), empty where the
	// daemon gives none and so takes no entry.
	Identity string
	// Harness is the Bot's engine, and APIKey whether it runs on a key.
	Harness string
	APIKey  bool
	// Unisolatable is the daemon's word that the Bot may run without
	// isolation (OBJ-12), false where the daemon does not say.
	Unisolatable bool
	// KeptOff is the daemon's word that the choice to turn the Bot's
	// isolation off is kept, whether or not it takes effect (OBJ-12).
	KeptOff bool
	// Busy says the Bot has a task in hand, and Stopped that its owner
	// or this app stopped it.
	Busy, Stopped bool
}

// SwitchFacts reads them of the Bot name.
func (c *Client) SwitchFacts(ctx context.Context, name string) (SwitchFacts, error) {
	if err := c.Check(ctx); err != nil {
		return SwitchFacts{}, err
	}
	path := objectPath(v1alpha1.KindBot, name)
	a, err := send(ctx, http.MethodGet, path, nil)
	if err != nil {
		return SwitchFacts{}, err
	}
	if a.status != http.StatusOK {
		return SwitchFacts{}, a.failure(http.MethodGet, path)
	}
	var entry v1alpha1.Entry
	var bot v1alpha1.Bot
	if err := errors.Join(json.Unmarshal(a.body, &entry), json.Unmarshal(entry.Object, &bot)); err != nil {
		return SwitchFacts{}, fmt.Errorf("read the Bot: %w", err)
	}
	return SwitchFacts{
		Identity: entry.Identity, Harness: bot.Spec.Agent.Harness, APIKey: entry.AuthKind == "apiKey",
		Unisolatable: entry.Unisolatable, KeptOff: entry.IsolationOff, Busy: entry.Activity != nil && entry.Activity.Current != nil, Stopped: entry.Stopped,
	}, nil
}

// ErrSwitchUnstated is Isolation's answer for a bot that runs without
// isolation at a daemon that does not say since when.
var ErrSwitchUnstated = errors.New("the daemon does not say when the isolation was switched")

// Isolation says how name's isolation stands (OBJ-12): the same answer
// only while the Bot is the same one and was not switched, and empty
// where it never was, or the daemon holds no such Bot.
func (c *Client) Isolation(ctx context.Context, name string) (string, error) {
	if err := c.Check(ctx); err != nil {
		return "", err
	}
	path := objectPath(v1alpha1.KindBot, name)
	a, err := send(ctx, http.MethodGet, path, nil)
	if err != nil {
		return "", err
	}
	switch a.status {
	case http.StatusOK:
	case http.StatusNotFound:
		return "", nil
	default:
		return "", a.failure(http.MethodGet, path)
	}
	var entry v1alpha1.Entry
	if err := json.Unmarshal(a.body, &entry); err != nil {
		return "", fmt.Errorf("read the Bot: %w", err)
	}
	if entry.IsolationChangedAt == nil {
		// A daemon that does not say when cannot be read as never.
		if entry.Unisolated {
			return "", ErrSwitchUnstated
		}
		return "", nil
	}
	return entry.Identity + "/" + entry.IsolationChangedAt.UTC().Format(time.RFC3339Nano), nil
}

// Describe reads the Bot name whole, or answers ErrNotFound.
func (c *Client) Describe(ctx context.Context, name string) (Described, error) {
	if err := c.Check(ctx); err != nil {
		return Described{}, err
	}
	path := objectPath(v1alpha1.KindBot, name)
	a, err := send(ctx, http.MethodGet, path, nil)
	if err != nil {
		return Described{}, err
	}
	if a.status != http.StatusOK {
		return Described{}, a.failure(http.MethodGet, path)
	}
	var entry v1alpha1.Entry
	if err := json.Unmarshal(a.body, &entry); err != nil {
		return Described{}, fmt.Errorf("read the Bot: %w", err)
	}
	var bot v1alpha1.Bot
	if err := json.Unmarshal(entry.Object, &bot); err != nil || bot.Kind != v1alpha1.KindBot {
		return Described{}, errors.Join(errors.New("the answer holds no Bot"), err)
	}
	settings := settingsOf(bot)
	if hosts, ok := declaredEgress(bot.Bot); ok {
		settings.Environment.Internet = hosts
	}
	settings.Screen = screenSettingOf(bot.Bot)
	if namesNoClass(bot) {
		if settings.Environment.Kind, err = c.madeIn(ctx, name); err != nil {
			return Described{}, err
		}
	}
	return Described{
		Name:        bot.Name,
		Held:        heldOf(entry),
		Settings:    settings,
		Stopped:     entry.Stopped,
		Stopping:    entry.Stopping,
		Accounts:    bot.Spec.Agent.Accounts,
		ScreenHosts: screenHostsOf(bot.Bot),
		object:      bot,

		confinedReason: entry.ConfinedReason,
		atWork: entry.Activity != nil && (entry.Activity.Current != nil ||
			slices.ContainsFunc(entry.Activity.Items, func(i v1alpha1.WorkItem) bool { return i.State == v1alpha1.ItemRunning })),
	}, nil
}

// namesNoClass reports whether bot's home workspace is one of a
// template that names no WorkspaceClass.
func namesNoClass(bot v1alpha1.Bot) bool {
	return slices.ContainsFunc(bot.Spec.Workspaces, func(w declared.WorkspaceAttachment) bool {
		return w.Name == homeWorkspace && w.Template != nil && bot.OldForm.Classes[w.Name] == ""
	})
}

// madeIn is the kind the daemon answers a workspace of the Bot name is
// made in, and "" where it holds none of a kind of Kinds.
func (c *Client) madeIn(ctx context.Context, name string) (WorkspaceKind, error) {
	var held v1alpha1.List[v1alpha1.Workspace]
	if err := c.read(ctx, v1alpha1.Prefix+"/workspaces", &held); err != nil {
		return "", err
	}
	for _, w := range held.Items {
		if kind := WorkspaceKind(w.Provider); w.For.Kind == v1alpha1.KindBot && w.For.Name == name && kind.Valid() {
			return kind, nil
		}
	}
	return "", nil
}

func settingsOf(bot v1alpha1.Bot) Settings {
	spec := bot.Spec
	s := Settings{
		Definition: Definition{
			Role:         spec.Persona.Role,
			Soul:         spec.Persona.Soul,
			Instructions: spec.Persona.Instructions,
			Harness:      spec.Agent.Harness,
			Model:        spec.Agent.Model,
			WorkerModel:  spec.Agent.WorkerModel,
		},
		Environment: Environment{
			Internet: []string{},
			Files:    declared.LifetimeBot,
			Size:     StandardClass,
			Image:    StandardImage,
			Runtime:  RuntimeHostSandbox,
		},
	}
	for _, e := range spec.Permissions.Egress {
		s.Environment.Internet = append(s.Environment.Internet, e.Host)
	}
	for _, w := range spec.Workspaces {
		if w.Name == homeWorkspace && w.Template != nil {
			s.Environment.Files, s.Environment.Size = w.Template.Lifetime, bot.OldForm.Classes[w.Name]
		}
	}
	s.Environment.Kind = KindOfClass(s.Environment.Size)
	if s.Environment.Kind != "" {
		s.Environment.Runtime = s.Environment.Kind.Runtime()
	}
	return s
}

// apply writes s onto bot's spec and leaves what a form does not edit as it
// was: secrets, services, placement, any other workspace and every
// tools entry, to which it adds the hub's where the Bot declares none.
func apply(bot *v1alpha1.Bot, s Settings) {
	spec := &bot.Spec
	declareHub(spec)
	spec.Persona.Role = s.Definition.Role
	spec.Persona.Soul = s.Definition.Soul
	spec.Persona.Instructions = s.Definition.Instructions
	spec.Agent.Harness = s.Definition.Harness
	spec.Agent.Model = s.Definition.Model
	spec.Agent.WorkerModel = s.Definition.WorkerModel
	spec.Permissions.Egress = nil
	for _, host := range s.Environment.Internet {
		spec.Permissions.Egress = append(spec.Permissions.Egress, declared.EgressPermission{Host: host})
	}
	home := declared.WorkspaceAttachment{Name: homeWorkspace, Template: &declared.WorkspaceTemplate{Lifetime: s.Environment.Files}}
	before := bot.OldForm.Classes[homeWorkspace]
	bot.NameClass(homeWorkspace, s.Environment.Size)
	for i, w := range spec.Workspaces {
		if w.Name == homeWorkspace {
			// What the workspace states of its resources is kept while its
			// class is; a new class says its own.
			if w.Template != nil && before == s.Environment.Size {
				home.Template.Resources = w.Template.Resources
			}
			spec.Workspaces[i] = home
			return
		}
	}
	spec.Workspaces = append(spec.Workspaces, home)
}

// declaresHub reports whether spec declares the hub's tools entry.
func declaresHub(spec declared.BotSpec) bool {
	return slices.ContainsFunc(spec.Permissions.Tools, func(t declared.ToolPermission) bool { return t.Name == HubEntry })
}

// declareHub adds the hub's tools entry to spec where it declares none.
// The entry names no server: its tools are the hub's, which the place
// serves in the garam mode.
func declareHub(spec *declared.BotSpec) {
	if !declaresHub(*spec) {
		spec.Permissions.Tools = append(spec.Permissions.Tools, declared.ToolPermission{Name: HubEntry})
	}
}

// standardClass is the class the packaged place declares.
func standardClass() v1alpha1.WorkspaceClass {
	class := v1alpha1.WorkspaceClass{Spec: v1alpha1.WorkspaceClassSpec{
		Provider: standardProvider,
		Resources: v1alpha1.WorkspaceResources{
			CPU:    resource.MustParse("2"),
			Memory: resource.MustParse("4Gi"),
			Disk:   resource.MustParse("20Gi"),
		},
	}}
	class.Name = StandardClass
	return class
}

// ensureClass makes sure the place holds the class a form names. A
// place that holds it, from a file or from the app, is left as it is;
// one without the standard class gets it. Another size that is missing
// is ErrNoClass. A bot that names no class needs none, and neither does
// a daemon that holds no such kind and answers that it does not know
// it.
func (c *Client) ensureClass(ctx context.Context, name string) error {
	if name == "" {
		return nil
	}
	classes, err := c.WorkspaceClasses(ctx)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if slices.ContainsFunc(classes, func(class WorkspaceClass) bool { return class.Name == name }) {
		return nil
	}
	kind := KindOfClass(name)
	if kind == "" {
		return errorx.Wrap(ErrNoClass, fmt.Sprintf("size %q", name))
	}
	if _, err := c.Create(ctx, OfWorkspaceClass(standardClass())); err != nil && !errors.Is(err, ErrExists) {
		return err
	}
	return nil
}

// annotationDeclaration holds the ID of the declaration that wrote a
// Bot. An update keeps the object's metadata, so it outlives edits.
const annotationDeclaration = "garam.sh/declaration"

// CreateOption sets what a new Bot carries beside its settings.
type CreateOption func(*v1alpha1.Bot)

// DeclaredAs marks a new Bot as the one the declaration id wrote.
func DeclaredAs(id string) CreateOption {
	return func(bot *v1alpha1.Bot) {
		if id != "" {
			bot.Annotations = map[string]string{annotationDeclaration: id}
		}
	}
}

// DeclaredAs answers the ID of the declaration that wrote the Bot, and
// "" for a Bot none did.
func (d Described) DeclaredAs() string {
	return d.object.Annotations[annotationDeclaration]
}

// CreateBot writes a new Bot of the place's own, named name, and makes
// sure its class exists. A name any Bot of the place holds, whether the
// app wrote it or garam did, is ErrExists, and nothing is written.
func (c *Client) CreateBot(ctx context.Context, name string, s Settings, opts ...CreateOption) (Held, error) {
	bots, err := c.Bots(ctx)
	if err != nil {
		return Held{}, err
	}
	if slices.ContainsFunc(bots, func(b Bot) bool { return b.Name == name }) {
		return Held{}, errorx.Wrap(ErrExists, fmt.Sprintf("a bot is already named %q", name))
	}
	if err := c.ensureClass(ctx, s.Environment.Size); err != nil {
		return Held{}, err
	}
	bot := v1alpha1.Bot{}
	bot.Name = name
	apply(&bot, s)
	bot.Spec.Placement = declared.PlacementShared
	for _, opt := range opts {
		opt(&bot)
	}
	return c.Create(ctx, OfBot(bot))
}

// sandboxRequiredSince is the release that keeps a Bot that requires a
// sandbox out of a workspace with none (OBJ-10). An earlier daemon keeps
// the annotation and runs the Bot, so who relies on it reads
// DaemonStatus.KeepsSandboxed.
const sandboxRequiredSince = "0.29.0"

// RequireSandbox has the Bot name require a sandbox, so that the daemon
// runs it in none of developer mode's workspaces. It is written without
// stopping the Bot: the daemon reads it at the Bot's next workspace
// request. A Bot that requires one already is left alone. It waits for
// no other change of the Bot: while one is under way it is ErrBotBusy.
func (c *Client) RequireSandbox(ctx context.Context, name string) error {
	before, err := c.Describe(ctx, name)
	if err != nil || before.RequiresSandbox() {
		return err
	}
	end, free := c.guard.tryTurn(name)
	if !free || c.guard.isDeleting(name) {
		if free {
			end()
		}
		return errorx.Wrap(ErrBotBusy, name)
	}
	defer end()
	before, err = c.Describe(ctx, name)
	if err != nil {
		return err
	}
	if err := before.own(); err != nil {
		return err
	}
	if before.RequiresSandbox() {
		return nil
	}
	return c.replaceBot(ctx, name, requireSandbox)
}

// RequiringSandbox declares a new Bot that requires a sandbox.
func RequiringSandbox() CreateOption { return requireSandbox }

func requireSandbox(bot *v1alpha1.Bot) {
	if bot.Annotations == nil {
		bot.Annotations = map[string]string{}
	}
	bot.Annotations[v1alpha1.SandboxAnnotation] = "true"
}

// RequiresSandbox says the Bot runs in no workspace without a sandbox.
func (d Described) RequiresSandbox() bool {
	value, ok := d.object.Annotations[v1alpha1.SandboxAnnotation]
	return ok && value != "false"
}

// own refuses a Bot the app may not write: one read from a file, or
// another owner's.
func (d Described) own() error {
	switch {
	case d.Origin == v1alpha1.OriginFile:
		return errorx.Wrap(ErrReadOnly, d.Name)
	case d.Owner != v1alpha1.OwnerCluster:
		return errorx.Wrap(ErrOwnerConflict, d.Name)
	}
	return nil
}

// UpdateBot replaces the Bot name's settings after its current task:
// it stops the Bot after the task, waits until the task has ended,
// replaces the object at the revision it then has, and starts it again.
// Changes of one Bot run one after another. A Bot that is being deleted,
// or is stopping already, is ErrBotBusy. A Bot that was stopped stays so.
// A daemon too old to wait for the task is ErrUnsupported and the Bot is
// left alone. Whatever fails after the stop, ctx ending while the task
// runs among it, starts the Bot again on the spec it had.
func (c *Client) UpdateBot(ctx context.Context, name string, s Settings) error {
	if s.Screen != nil {
		if err := checkScreenHosts(s.Screen.Hosts); err != nil {
			return err
		}
	}
	return c.editObject(ctx, name, func() error { return c.ensureClass(ctx, s.Environment.Size) }, nil,
		func(bot *v1alpha1.Bot) {
			_, narrowedBefore := declaredEgress(bot.Bot)
			before := egressOf(bot.Spec)
			screen := screenBefore(bot.Bot)
			apply(bot, s)
			delete(bot.Annotations, AnnotationDeclaredEgress)
			if narrowedBefore {
				// An organization governs this Bot: the form writes the
				// owner's hosts and the Bot stays as narrowed as it was.
				keepNarrowed(&bot.Bot, before)
			}
			applyScreen(&bot.Bot, s.Screen, screen)
		})
}

// DeclareHub makes the Bot name declare the hub's tools entry, as
// every Bot the app writes does, by an update after its current task as
// UpdateBot's: a Bot written before the app declared the entry gains it.
// A Bot that declares it is left alone, and one the app may not write
// is ErrReadOnly or ErrOwnerConflict.
func (c *Client) DeclareHub(ctx context.Context, name string) error {
	bot, err := c.Describe(ctx, name)
	if err != nil {
		return err
	}
	if declaresHub(bot.object.Spec) {
		return nil
	}
	return c.edit(ctx, name, nil, declareHub)
}

// SetHarness has the Bot name run on harness, adding to its egress the
// hosts it lacks, by an update after its current task as UpdateBot's.
// Its instructions, its workspaces and the rest of its spec stay, so
// its home, and the memory in it, does too. Its models do not: a
// model is one harness's name, so the new harness runs its own.
func (c *Client) SetHarness(ctx context.Context, name, harness string, hosts []string) error {
	return c.edit(ctx, name, nil, func(spec *declared.BotSpec) {
		spec.Agent.Harness = harness
		spec.Agent.Model = ""
		spec.Agent.WorkerModel = ""
		for _, host := range hosts {
			if !slices.ContainsFunc(spec.Permissions.Egress,
				func(e declared.EgressPermission) bool { return e.Host == host }) {
				spec.Permissions.Egress = append(spec.Permissions.Egress, declared.EgressPermission{Host: host})
			}
		}
	})
}

// SetSoul gives the Bot name the SOUL soul after its current task, and
// leaves whatever else it declares as it then is.
func (c *Client) SetSoul(ctx context.Context, name, soul string) error {
	return c.editUnless(ctx, name, nil,
		func(bot Described) bool { return bot.object.Spec.Persona.Soul == soul },
		func(spec *declared.BotSpec) { spec.Persona.Soul = soul })
}

// SetModel has the Bot name run model, empty for its harness's own, by
// an update after its current task as UpdateBot's. The rest of its spec
// stays. A Bot that runs model already is left alone, not restarted.
func (c *Client) SetModel(ctx context.Context, name, model string) error {
	return c.editUnless(ctx, name, nil,
		func(bot Described) bool { return bot.object.Spec.Agent.Model == model },
		func(spec *declared.BotSpec) { spec.Agent.Model = model })
}

// SetAccounts has the Bot name run on accounts of its harness, by an
// update after its current task as UpdateBot's.
func (c *Client) SetAccounts(ctx context.Context, name string, accounts []string) error {
	return c.editUnless(ctx, name, nil,
		func(bot Described) bool { return slices.Equal(bot.object.Spec.Agent.Accounts, accounts) },
		func(spec *declared.BotSpec) { spec.Agent.Accounts = accounts })
}

// edit changes the Bot name's object by change after its current task:
// it refuses a Bot the app may not write, runs ready where it is given,
// stops the Bot after the task, waits until the Bot has stopped, which
// is when the task has ended, changes the object at the revision it
// then has, and starts it again. A Bot that was stopped stays so. Where
// ctx ends while the task runs, or a start cancels the stop, nothing is
// changed, and the Bot is started again on the spec it had.
func (c *Client) edit(ctx context.Context, name string, ready func() error, change func(*declared.BotSpec)) error {
	return c.editUnless(ctx, name, ready, nil, change)
}

// editUnless is edit that leaves the Bot alone, running, where done
// says the Bot is as the change would make it. done reads the Bot in
// the turn, after every change queued before this one has ended, so it
// does not judge a Bot an earlier change is about to alter.
func (c *Client) editUnless(ctx context.Context, name string, ready func() error, done func(Described) bool, change func(*declared.BotSpec)) error {
	return c.editObject(ctx, name, ready, done, func(bot *v1alpha1.Bot) { change(&bot.Spec) })
}

// editObject is editUnless for a change that reads or writes more of
// the object than its spec.
func (c *Client) editObject(ctx context.Context, name string, ready func() error, done func(Described) bool, change func(*v1alpha1.Bot)) error {
	if c.guard.isDeleting(name) {
		return errorx.Wrap(ErrBotBusy, name)
	}
	end, err := c.guard.turn(ctx, name)
	if err != nil {
		return err
	}
	defer end()
	// A delete asked while this change queued is not undone by it.
	if c.guard.isDeleting(name) {
		return errorx.Wrap(ErrBotBusy, name)
	}
	before, err := c.Describe(ctx, name)
	if err != nil {
		return err
	}
	if err := before.own(); err != nil {
		return err
	}
	if done != nil && done(before) {
		return nil
	}
	if before.Stopping {
		// Another stop is pending, whose Bot starting again would
		// cancel it.
		return errorx.Wrap(ErrBotBusy, name)
	}
	if ready != nil {
		if err := ready(); err != nil {
			return err
		}
	}
	if !before.Stopped {
		// A stop of the bot ends the task of each of its chats (STOP-12),
		// so the change waits for theirs as it does for its own.
		if err := c.waitForChats(ctx, name); err != nil {
			return err
		}
		if _, err := c.Stop(ctx, name, StopAfterCurrent); err != nil {
			return err
		}
		if err := c.wait(ctx, name); err != nil {
			// The Bot goes on as it was, on its old spec: the stop
			// pending is cancelled by a start that the end of ctx
			// does not stop.
			return errors.Join(err, c.resume(ctx, name))
		}
	}
	err = c.replaceBot(ctx, name, change)
	if before.Stopped {
		return err
	}
	if startErr := c.startAgain(ctx, name); startErr != nil {
		err = errors.Join(err, fmt.Errorf("%s is stopped and was not started again: %w", name, startErr))
	}
	return err
}

// waitForChats waits until no chat of the Bot name has a task in hand.
// It is dropped as wait is, and then nothing was changed.
func (c *Client) waitForChats(ctx context.Context, name string) error {
	waitCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	defer c.guard.waiting(name, cancel)()
	err := c.awaitChats(waitCtx, name)
	if err != nil && ctx.Err() == nil && errors.Is(context.Cause(waitCtx), ErrChangeCancelled) {
		return errorx.Wrap(ErrChangeCancelled, name)
	}
	return err
}

func (c *Client) awaitChats(ctx context.Context, name string) error {
	for {
		sides, err := c.SidesOf(ctx, name)
		if err != nil {
			return err
		}
		busy := false
		for _, side := range sides {
			if side.Kind != SideChat || busy {
				continue
			}
			facts, err := c.SwitchFacts(ctx, side.Name)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
			busy = facts.Busy
		}
		if !busy {
			return nil
		}
		if err := c.sleep(ctx, deletePoll); err != nil {
			return fmt.Errorf("a chat of %s is at work and %s was not changed: %w", name, name, err)
		}
	}
}

// wait is awaitStopped as a change that can be dropped: while it runs,
// ChangePending is true and CancelChange ends it with ErrChangeCancelled.
func (c *Client) wait(ctx context.Context, name string) error {
	waitCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	defer c.guard.waiting(name, cancel)()
	err := c.awaitStopped(waitCtx, name)
	if err != nil && ctx.Err() == nil && errors.Is(context.Cause(waitCtx), ErrChangeCancelled) {
		return errorx.Wrap(ErrChangeCancelled, name)
	}
	return err
}

// ChangePending reports whether a change of the Bot name waits for its
// current task to end.
func (c *Client) ChangePending(name string) bool {
	return c.guard.isWaiting(name)
}

// CancelChange drops the change of the Bot name that waits for its
// task, which the change's caller is told by ErrChangeCancelled, and
// returns once the Bot runs on its old spec again. A Bot with no change
// waiting is ErrNoChange. The task is not stopped.
func (c *Client) CancelChange(ctx context.Context, name string) error {
	if !c.guard.cancelWait(name) {
		return errorx.Wrap(ErrNoChange, name)
	}
	end, err := c.guard.turn(ctx, name)
	if err != nil {
		return err
	}
	end()
	return nil
}

// resume starts the Bot name again after a wait that failed, unless
// the Bot is gone or someone started it. It is not cut off by ctx.
func (c *Client) resume(ctx context.Context, name string) error {
	ctx = context.WithoutCancel(ctx)
	if err := c.startAgain(ctx, name); err != nil && !errors.Is(err, ErrNotFound) {
		return fmt.Errorf("%s is stopping and was not started again: %w", name, err)
	}
	return nil
}

// awaitStopped waits until the Bot name has stopped, which a stop after
// the current task does once the task has ended. A Bot started again
// meanwhile is ErrStartedMeanwhile, one deleted is ErrNotFound, and ctx
// ending leaves the stop pending.
func (c *Client) awaitStopped(ctx context.Context, name string) error {
	for {
		bot, err := c.Describe(ctx, name)
		if err != nil {
			return err
		}
		switch {
		case bot.Stopped:
			return nil
		case !bot.Stopping:
			return errorx.Wrap(ErrStartedMeanwhile, name)
		}
		if err := c.sleep(ctx, deletePoll); err != nil {
			return fmt.Errorf("%s is stopping and was not changed: %w", name, err)
		}
	}
}

// replaceBot reads the Bot again, since a pending stop changed its
// revision (ACT-7), and replaces it, changed by change, at that revision.
func (c *Client) replaceBot(ctx context.Context, name string, change func(*v1alpha1.Bot)) error {
	now, err := c.Describe(ctx, name)
	if err != nil {
		return err
	}
	bot := now.object
	change(&bot)
	_, err = c.Replace(ctx, OfBot(bot), now.Revision)
	return err
}

// Deletion says how a delete after the current task came out.
type Deletion string

// The outcomes of DeleteAfterTask.
const (
	// Deleted is a Bot the place no longer holds.
	Deleted Deletion = "deleted"
	// Undone is a Bot started again while it waited to be deleted.
	Undone Deletion = "undone"
)

// DeleteAfterTask stops the Bot name after its current task and
// deletes it once it has stopped. Starting the Bot meanwhile undoes it
// and the Bot is kept. Where ctx ends first, which an app that quits
// does, the Bot stays stopped and is not deleted. A daemon too old to
// wait for the task, or to remove folders, is ErrUnsupported and the
// Bot is left alone. The Bot's folders go as removal says before it is
// deleted, so one whose folders stayed where they were is not deleted.
//
// Once it has stopped, its folders go, then chat is run, then the Bot is
// deleted; a failure there is a StepError. chat may be nil.
func (c *Client) DeleteAfterTask(ctx context.Context, name string, removal FolderRemoval,
	chat func(context.Context) error) (Deletion, error) {
	if err := c.requires(ctx, foldersSince); err != nil {
		return "", err
	}
	return c.deleteWhenStopped(ctx, name, StopAfterCurrent, &removal, chat)
}

// DeleteNow stops the Bot name at once, ending its task, and deletes it.
// A Bot the place no longer holds is deleted already. The owner's Bot
// is never asked to this: it is for a Bot nobody may keep running, such
// as one whose registration with an organization ended. Nobody was
// asked about its folders, so they stay.
func (c *Client) DeleteNow(ctx context.Context, name string) error {
	return c.deleteNow(ctx, name, nil)
}

// DeleteErrandBot is DeleteSide for the Bot of an errand. A Bot that
// does no errand is ErrOwnerConflict.
func (c *Client) DeleteErrandBot(ctx context.Context, name string) error {
	return c.deleteSide(ctx, name, func(kind SideKind) bool { return kind == SideErrand })
}

// DeleteIdleErrandBot is DeleteErrandBot for a Bot that has idled since
// before, which it looks at again as it deletes. One that has not, such
// as one started since it was listed, is left, and never stopped.
func (c *Client) DeleteIdleErrandBot(ctx context.Context, name string, before time.Time) error {
	defer c.guard.deletes(name)()
	end, err := c.guard.turn(ctx, name)
	if err != nil {
		return err
	}
	defer end()
	bot, err := c.Describe(ctx, name)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if bot.sideKind() != SideErrand {
		return ErrOwnerConflict
	}
	if bot.Stopping || !idleSince(bot.Stopped, bot.object.Annotations, before) {
		return nil
	}
	removal, err := c.sideRemoval(ctx)
	if err != nil {
		return err
	}
	_, err = c.deleteStopped(ctx, bot, removal, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// DeleteWithChat is DeleteNow that runs chat right before the Bot goes,
// as a deletion its owner asks for does.
func (c *Client) DeleteWithChat(ctx context.Context, name string,
	chat func(context.Context) error) error {
	return c.deleted(ctx, name, nil, chat)
}

func (c *Client) deleteNow(ctx context.Context, name string, removal *FolderRemoval) error {
	return c.deleted(ctx, name, removal, nil)
}

// deleted stops the Bot name at once and deletes it.
func (c *Client) deleted(ctx context.Context, name string, removal *FolderRemoval,
	chat func(context.Context) error) error {
	switch outcome, err := c.deleteWhenStopped(ctx, name, StopNow, removal, chat); {
	case errors.Is(err, ErrNotFound):
		return nil
	case err != nil:
		return err
	case outcome != Deleted:
		return fmt.Errorf("%s was started again while it was deleted", name)
	}
	return nil
}

func (c *Client) deleteWhenStopped(ctx context.Context, name string, mode StopMode,
	removal *FolderRemoval, chat func(context.Context) error) (Deletion, error) {
	// A change of the Bot that runs now ends first; one asked after
	// this is refused rather than starting the Bot again.
	defer c.guard.deletes(name)()
	end, err := c.guard.turn(ctx, name)
	if err != nil {
		return "", err
	}
	defer end()
	bot, err := c.Describe(ctx, name)
	if err != nil {
		return "", err
	}
	if err := bot.own(); err != nil {
		return "", err
	}
	if !bot.Stopped && !bot.Stopping {
		if _, err := c.Stop(ctx, name, mode); err != nil {
			return "", err
		}
	}
	for {
		if bot, err = c.Describe(ctx, name); err != nil {
			if errors.Is(err, ErrNotFound) {
				return Deleted, nil
			}
			return "", err
		}
		switch {
		case bot.Stopping:
		case bot.Stopped:
			return c.deleteStopped(ctx, bot, removal, chat)
		default:
			return Undone, nil
		}
		if err := c.sleep(ctx, deletePoll); err != nil {
			return "", fmt.Errorf("%s is stopping and was not deleted: %w", name, err)
		}
	}
}

func (c *Client) deleteStopped(ctx context.Context, bot Described, removal *FolderRemoval,
	chat func(context.Context) error) (Deletion, error) {
	if removal != nil {
		if err := c.removeBotFolders(ctx, bot.Name, *removal); err != nil {
			return "", &StepError{Step: StepFolders, Err: err}
		}
		if bot.sideKind() == "" {
			if err := c.removeWorkerFolders(ctx, bot.Name, *removal); err != nil {
				return "", &StepError{Step: StepFolders, Err: err}
			}
		}
	}
	if chat != nil {
		if err := chat(ctx); err != nil {
			// What runs with the chat names its own step where it is
			// not the chat.
			var step *StepError
			if errors.As(err, &step) {
				return "", step
			}
			return "", &StepError{Step: StepChat, Err: err}
		}
	}
	told := bot.sideKind() == "" && c.leaving != nil
	if told {
		if err := c.leaving(ctx, bot.Name); err != nil {
			return "", &StepError{Step: StepBot, Err: err}
		}
	}
	if err := c.Delete(ctx, bot.Owner, v1alpha1.KindBot, bot.Name); err != nil {
		var refused *refusal
		if told && errors.As(err, &refused) {
			if err := c.stayed(context.WithoutCancel(ctx), bot.Name); err != nil {
				slog.WarnContext(ctx, "a deletion the daemon refused is still kept as asked for", "bot", bot.Name, "error", err)
			}
		}
		return "", &StepError{Step: StepBot, Err: err}
	}
	if told {
		if err := c.gone(context.WithoutCancel(ctx), bot.Name); err != nil {
			slog.WarnContext(ctx, "what was kept of a deleted bot is not removed yet", "bot", bot.Name, "error", err)
		}
	}
	return Deleted, nil
}
