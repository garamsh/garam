package place

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// worksForSince is the release that runs a Bot for another as its
// worker, and stops and deletes it with that one (OBJ-13, STOP-12).
const worksForSince = "0.67.0"

// SideKind is what a side Bot does for the owner's Bot it is of.
type SideKind string

// The kinds of side Bots.
const (
	// SideErrand does an errand, confined.
	SideErrand SideKind = "errand"
	// SideChat holds another chat.
	SideChat SideKind = "chat"
	// SideWorker does work its lead handed over.
	SideWorker SideKind = "worker"
)

// Side is a Bot of the place that is none of the owner's: it does one
// piece of the work of theirs it is of, and no list of their Bots has it.
type Side struct {
	Name string
	Of   string
	Kind SideKind
}

// sideKind is what a Bot of annotations that works for worksFor is a
// side Bot as, and of which Bot. It is empty for the owner's.
func sideKind(annotations map[string]string, worksFor *declared.WorksFor) (of string, kind SideKind) {
	switch {
	case worksFor != nil && worksFor.As == declared.WorksAsChat:
		return worksFor.Bot, SideChat
	case worksFor != nil:
		return worksFor.Bot, SideWorker
	case annotations[annotationErrand] != "":
		return annotations[annotationErrand], SideErrand
	}
	return "", ""
}

// sideOf reads an entry as a side Bot, and answers false for any other
// object.
func sideOf(e v1alpha1.Entry) (Side, bool) {
	var object struct {
		Kind     string            `json:"kind"`
		Metadata metav1.ObjectMeta `json:"metadata"`
		Spec     struct {
			WorksFor *declared.WorksFor `json:"worksFor"`
		} `json:"spec"`
	}
	if json.Unmarshal(e.Object, &object) != nil || object.Kind != v1alpha1.KindBot {
		return Side{}, false
	}
	of, kind := sideKind(object.Metadata.Annotations, object.Spec.WorksFor)
	return Side{Name: object.Metadata.Name, Of: of, Kind: kind}, kind != ""
}

// sideKind is the kind of side Bot the Bot is, empty for the owner's.
func (d Described) sideKind() SideKind {
	_, kind := sideKind(d.object.Annotations, d.object.Spec.WorksFor)
	return kind
}

// SidesOf answers the side Bots of the owner's Bot bot, by name.
func (c *Client) SidesOf(ctx context.Context, bot string) ([]Side, error) {
	all, err := c.Sides(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(s Side) bool { return s.Of != bot }), nil
}

// Sides answers the side Bots of every Bot, by name.
func (c *Client) Sides(ctx context.Context) ([]Side, error) {
	objects, err := c.list(ctx, v1alpha1.KindBot)
	if err != nil {
		return nil, err
	}
	sides := []Side{}
	for _, e := range objects {
		if side, ok := sideOf(e); ok {
			sides = append(sides, side)
		}
	}
	slices.SortFunc(sides, func(a, b Side) int { return strings.Compare(a.Name, b.Name) })
	return sides, nil
}

// workerBot is the Bot name that does work the owner's Bot of handed
// over, told guide: that Bot's role, skills, engine, accounts and hosts,
// and nothing else it has. Each field is named, so one added to a Bot is
// not carried unseen. model is one of its engine, and that Bot's own
// where it is empty. It works in a sandbox of this PC, whatever place
// that Bot works in.
func workerBot(name string, of Described, guide, model string) v1alpha1.Bot {
	was := of.object.Spec
	bot := v1alpha1.Bot{}
	bot.Name = name
	bot.Annotations = map[string]string{v1alpha1.SandboxAnnotation: "true"}
	bot.Spec.Persona = declared.Persona{Role: was.Persona.Role, Instructions: guide}
	for _, f := range was.Persona.Config {
		if strings.HasPrefix(f.Path, skillsFolder) {
			bot.Spec.Persona.Config = append(bot.Spec.Persona.Config, f)
		}
	}
	bot.Spec.Agent = declared.Agent{
		Harness: was.Agent.Harness, Model: cmp.Or(model, was.Agent.Model),
		Accounts: slices.Clone(was.Agent.Accounts), Auth: was.Agent.Auth, PaidKeys: was.Agent.PaidKeys, Confined: was.Agent.Confined,
	}
	if model == "" {
		// It would take the place of a model that was asked for.
		bot.Spec.Agent.WorkerModel = was.Agent.WorkerModel
	}
	declareHub(&bot.Spec)
	// A list of hosts says what it does with how far the internet is open.
	bot.Spec.Permissions.Egress, bot.Spec.Permissions.Internet = slices.Clone(was.Permissions.Egress), was.Permissions.Internet
	home := declared.WorkspaceTemplate{Lifetime: declared.LifetimeBot}
	if len(was.Workspaces) > 0 && was.Workspaces[0].Template != nil {
		home.Resources = *was.Workspaces[0].Template.Resources.DeepCopy()
	}
	bot.Spec.Workspaces = []declared.WorkspaceAttachment{{Name: homeWorkspace, Template: &home}}
	bot.NameClass(homeWorkspace, KindHostSandbox.Class())
	bot.Spec.Placement = declared.PlacementShared
	bot.Spec.WorksFor = &declared.WorksFor{Bot: of.Name, As: declared.WorksAsWorker}
	return bot
}

// DeclareWorker writes the Bot name that works for the owner's Bot of,
// as that Bot is now, with guide for its instructions and on model, or
// that Bot's where it is empty. A Bot of the name is stopped first, and
// keeps its workspace. A daemon that knows no such Bot is ErrUnsupported.
func (c *Client) DeclareWorker(ctx context.Context, name, of, guide, model string) error {
	if err := c.requires(ctx, worksForSince); err != nil {
		return err
	}
	lead, err := c.Describe(ctx, of)
	if err != nil {
		return err
	}
	return c.declareSide(ctx, SideWorker, workerBot(name, lead, guide, model))
}

// chatsSince is the release whose chats have their bot's screen, held by
// one turn of the bot and its chats at a time (SCREEN-13). Before it a
// chat takes its turn as its bot.
const chatsSince = "0.73.0"

// chatBot is the Bot name that holds another chat of the owner's Bot of:
// all that Bot is. It shares that Bot's home, so its workspaces are
// written as that Bot's are, class included.
func chatBot(name string, of Described) v1alpha1.Bot {
	bot := v1alpha1.Bot{}
	bot.Name = name
	if required, ok := of.object.Annotations[v1alpha1.SandboxAnnotation]; ok {
		bot.Annotations = map[string]string{v1alpha1.SandboxAnnotation: required}
	}
	bot.Spec = *of.object.Spec.DeepCopy()
	bot.OldForm.Classes = maps.Clone(of.object.OldForm.Classes)
	bot.Spec.WorksFor = &declared.WorksFor{Bot: of.Name, As: declared.WorksAsChat}
	return bot
}

// DeclareChat writes the Bot name that holds a chat of the owner's Bot
// of, as that Bot is now. One that already is so is left as it is, and
// one that differs is stopped and written anew. A daemon that knows no
// such Bot is ErrUnsupported, and a Bot of the name that is no chat is
// ErrOwnerConflict.
func (c *Client) DeclareChat(ctx context.Context, name, of string) error {
	if err := c.requires(ctx, chatsSince); err != nil {
		return err
	}
	lead, err := c.Describe(ctx, of)
	if err != nil {
		return err
	}
	bot := chatBot(name, lead)
	held, err := c.Describe(ctx, name)
	if err == nil && held.sideKind() == SideChat && sameBot(held, bot) {
		return nil
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	return c.declareSide(ctx, SideChat, bot)
}

// sameBot reports whether held is declared as bot is.
func sameBot(held Described, bot v1alpha1.Bot) bool {
	return equality.Semantic.DeepEqual(held.object.Spec, bot.Spec) &&
		maps.Equal(held.object.OldForm.Classes, bot.OldForm.Classes) &&
		held.object.Annotations[annotationDeclared] == bot.Annotations[annotationDeclared] &&
		held.object.Annotations[v1alpha1.SandboxAnnotation] == bot.Annotations[v1alpha1.SandboxAnnotation]
}

// declareSide has the place hold bot, a side Bot of kind, stopping the
// one of its name first. A Bot of the name that is no such side Bot is
// ErrOwnerConflict.
func (c *Client) declareSide(ctx context.Context, kind SideKind, bot v1alpha1.Bot) error {
	held, err := c.Describe(ctx, bot.Name)
	if errors.Is(err, ErrNotFound) {
		_, err = c.Create(ctx, OfBot(bot))
		return err
	}
	if err != nil {
		return err
	}
	if held.sideKind() != kind {
		return ErrOwnerConflict
	}
	if held, err = c.stopped(ctx, held); err != nil {
		return err
	}
	if sameBot(held, bot) {
		return nil
	}
	_, err = c.Replace(ctx, OfBot(bot), held.Revision)
	return err
}

// RestSide stops the chat's Bot name where the daemon says nothing of it
// is in hand, and reports whether it is at rest. One the daemon holds
// none of is.
func (c *Client) RestSide(ctx context.Context, name string) (bool, error) {
	bot, err := c.Describe(ctx, name)
	if errors.Is(err, ErrNotFound) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	switch {
	case bot.sideKind() != SideChat:
		return false, ErrOwnerConflict
	case bot.Stopped || bot.Stopping:
		return true, nil
	case bot.atWork:
		return false, nil
	}
	// A task that began meanwhile ends first.
	if _, err := c.Stop(ctx, name, StopAfterCurrent); err != nil {
		return false, err
	}
	return true, nil
}

// StopSide stops the side Bot name at once, ending its task, and answers
// it once it has stopped. The owner's Bot is ErrOwnerConflict.
func (c *Client) StopSide(ctx context.Context, name string) (Described, error) {
	bot, err := c.Describe(ctx, name)
	if err != nil {
		return Described{}, err
	}
	if bot.sideKind() == "" {
		return Described{}, ErrOwnerConflict
	}
	return c.stopped(ctx, bot)
}

// stopped stops bot at once and answers it once it has stopped.
func (c *Client) stopped(ctx context.Context, bot Described) (Described, error) {
	if bot.Stopped {
		return bot, nil
	}
	if _, err := c.Stop(ctx, bot.Name, StopNow); err != nil {
		return Described{}, err
	}
	if err := c.awaitStopped(ctx, bot.Name); err != nil {
		return Described{}, err
	}
	return c.Describe(ctx, bot.Name)
}

// DeleteSide is DeleteNow for a side Bot, whose folders and
// conversations are removed for good: they are no record of the owner's,
// so none goes to the trash or stays to be listed. A daemon that removes
// no folders keeps them. The owner's Bot is ErrOwnerConflict, and one
// that is gone is deleted.
func (c *Client) DeleteSide(ctx context.Context, name string) error {
	return c.deleteSide(ctx, name, func(kind SideKind) bool { return kind != "" })
}

// workers answers the names of the Bots that do work the owner's Bot bot
// handed over.
func (c *Client) workers(ctx context.Context, bot string) ([]string, error) {
	sides, err := c.SidesOf(ctx, bot)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, s := range sides {
		if s.Kind == SideWorker {
			names = append(names, s.Name)
		}
	}
	return names, nil
}

// removeWorkerFolders removes the folders of the workers of the Bot bot
// as its own go. Deleting the Bot deletes them, and would leave their
// folders behind as those of Bots the place no longer holds.
func (c *Client) removeWorkerFolders(ctx context.Context, bot string, r FolderRemoval) error {
	names, err := c.workers(ctx, bot)
	if err != nil {
		return err
	}
	for _, name := range names {
		if _, err := c.StopSide(ctx, name); err != nil {
			return err
		}
		if err := c.removeBotFolders(ctx, name, r); err != nil {
			return err
		}
	}
	return nil
}

// DeleteSideWith is DeleteSide for a side Bot whose folders may hold
// what its owner wants: they go as removal says. One that is gone is
// deleted.
func (c *Client) DeleteSideWith(ctx context.Context, name string, removal FolderRemoval) error {
	bot, err := c.Describe(ctx, name)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if bot.sideKind() == "" {
		return ErrOwnerConflict
	}
	if err := c.requires(ctx, foldersSince); err != nil {
		return err
	}
	return c.deleteNow(ctx, name, &removal)
}

func (c *Client) deleteSide(ctx context.Context, name string, may func(SideKind) bool) error {
	bot, err := c.Describe(ctx, name)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !may(bot.sideKind()) {
		return ErrOwnerConflict
	}
	removal, err := c.sideRemoval(ctx)
	if err != nil {
		return err
	}
	return c.deleteNow(ctx, name, removal)
}

// sideRemoval is what goes of a side Bot's folders, nil where the daemon
// removes none.
func (c *Client) sideRemoval(ctx context.Context) (*FolderRemoval, error) {
	switch err := c.requires(ctx, foldersSince); {
	case errors.Is(err, ErrUnsupported):
		return nil, nil
	case err != nil:
		return nil, err
	}
	return &FolderRemoval{Conversations: true, Permanent: true}, nil
}
