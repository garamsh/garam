package place

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// confinedSince is the release that runs a confined Bot and says why a
// Bot could not be one (OBJ-11).
const confinedSince = "0.36.0"

// annotationErrand marks a Bot that does an errand of the Bot it names.
// No list of the owner's Bots has it.
const annotationErrand = "garam.sh/errand"

// annotationDeclared holds the day, by UTC, an errand's Bot was last
// declared for a run.
const annotationDeclared = "garam.sh/errand-declared"

// errandHosts are the hosts an errand's Bot reaches: its engine's own.
// It is never empty, since a Bot that names none is held to none.
var errandHosts = []string{"api.anthropic.com", "platform.claude.com"}

// Configuration the Bot of an errand has as its owner's has it: the
// skills, and the text its harness reads beside the instructions.
const (
	skillsFolder = "skills/"
	guideFile    = "CLAUDE.md"
)

// ConfinedReason answers why the Bot name would do no work confined, as
// the daemon names it and empty where it would. A daemon that knows no
// confined Bot is ErrUnsupported.
func (c *Client) ConfinedReason(ctx context.Context, name string) (string, error) {
	if err := c.requires(ctx, confinedSince); err != nil {
		return "", err
	}
	bot, err := c.Describe(ctx, name)
	return bot.confinedReason, err
}

// Files answers what the Bot's configuration holds of its skills, by
// each file's path in the skills' folder, and its guide.
func (d Described) Files() (skills map[string]string, guide string) {
	skills = map[string]string{}
	for _, f := range d.object.Spec.Persona.Config {
		if path, ok := strings.CutPrefix(f.Path, skillsFolder); ok {
			skills[path] = f.Content
		} else if f.Path == guideFile {
			guide = f.Content
		}
	}
	return skills, guide
}

// errandBot is the Bot name that does errands of the owner's Bot of: who
// it is, its skills, its engine and its accounts, and nothing else it
// has. Each field is named, so one added to a Bot is not carried unseen.
// It works where the host sandbox keeps it, whatever place the owner's
// Bot works in.
func errandBot(name string, of Described, soul, instructions string, auth declared.AgentAuth) v1alpha1.Bot {
	was := of.object.Spec
	bot := v1alpha1.Bot{}
	bot.Name = name
	bot.Annotations = map[string]string{
		annotationErrand:   of.Name,
		annotationDeclared: time.Now().UTC().Format(time.DateOnly),
	}
	bot.Spec.Persona = declared.Persona{Role: was.Persona.Role, Soul: soul, Instructions: instructions}
	for _, f := range was.Persona.Config {
		if f.Path == guideFile || strings.HasPrefix(f.Path, skillsFolder) {
			bot.Spec.Persona.Config = append(bot.Spec.Persona.Config, f)
		}
	}
	bot.Spec.Agent = declared.Agent{
		Harness: was.Agent.Harness, Model: was.Agent.Model, WorkerModel: was.Agent.WorkerModel,
		Accounts: slices.Clone(was.Agent.Accounts), Auth: cmp.Or(auth, was.Agent.Auth), PaidKeys: was.Agent.PaidKeys, Confined: true,
	}
	declareHub(&bot.Spec)
	for _, host := range errandHosts {
		bot.Spec.Permissions.Egress = append(bot.Spec.Permissions.Egress, declared.EgressPermission{Host: host})
	}
	bot.Spec.Workspaces = []declared.WorkspaceAttachment{{Name: homeWorkspace, Template: &declared.WorkspaceTemplate{Lifetime: declared.LifetimeBot}}}
	bot.NameClass(homeWorkspace, KindHostSandbox.Class())
	bot.Spec.Placement = declared.PlacementShared
	return bot
}

// DeclareErrand writes the Bot name that does errands of the owner's Bot
// of, with soul and instructions, as that Bot is now. auth is how it
// reaches its model, and the owner's bot's where it is empty. A Bot of
// the name is stopped first, and keeps its workspace.
func (c *Client) DeclareErrand(ctx context.Context, name, of, soul, instructions string, auth declared.AgentAuth) error {
	if err := c.requires(ctx, confinedSince); err != nil {
		return err
	}
	owners, err := c.Describe(ctx, of)
	if err != nil {
		return err
	}
	bot := errandBot(name, owners, soul, instructions, auth)
	held, err := c.Describe(ctx, name)
	if errors.Is(err, ErrNotFound) {
		_, err = c.Create(ctx, OfBot(bot))
		return err
	}
	if err != nil {
		return err
	}
	if held.object.Annotations[annotationErrand] == "" {
		return ErrOwnerConflict
	}
	if held, err = c.StopErrand(ctx, name); err != nil {
		return err
	}
	if equality.Semantic.DeepEqual(held.object.Spec, bot.Spec) &&
		maps.Equal(held.object.OldForm.Classes, bot.OldForm.Classes) &&
		held.object.Annotations[annotationDeclared] == bot.Annotations[annotationDeclared] {
		return nil
	}
	_, err = c.Replace(ctx, OfBot(bot), held.Revision)
	return err
}

// StopErrand stops the errand's Bot name at once, ending its task, and
// answers it once it has stopped.
func (c *Client) StopErrand(ctx context.Context, name string) (Described, error) {
	bot, err := c.Describe(ctx, name)
	if err != nil || bot.Stopped {
		return bot, err
	}
	if _, err := c.Stop(ctx, name, StopNow); err != nil {
		return Described{}, err
	}
	if err := c.awaitStopped(ctx, name); err != nil {
		return Described{}, err
	}
	return c.Describe(ctx, name)
}

// idleSince reports whether an errand's Bot with annotations is stopped
// and was last declared before the day of before. One that says no day
// is not idle.
func idleSince(stopped bool, annotations map[string]string, before time.Time) bool {
	declared := annotations[annotationDeclared]
	return stopped && declared != "" && declared < before.UTC().Format(time.DateOnly)
}

// IdleErrandBots answers the names of the Bots that do errands and have
// idled since before.
func (c *Client) IdleErrandBots(ctx context.Context, before time.Time) ([]string, error) {
	objects, err := c.list(ctx, v1alpha1.KindBot)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, e := range objects {
		var object struct {
			Metadata metav1.ObjectMeta `json:"metadata"`
		}
		name, ok := errandOf(e)
		if !ok || json.Unmarshal(e.Object, &object) != nil {
			continue
		}
		if idleSince(e.Stopped, object.Metadata.Annotations, before) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, nil
}
