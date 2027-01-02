package place

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/lib/errorx"
)

// AnnotationDeclaredEgress holds the hosts the owner declared for a Bot
// whose declared egress an organization has narrowed (bot ADR 0083). The
// Bot's spec holds the narrowed hosts, which is what the daemon enforces,
// and the annotation keeps the rest so that a host the organization
// allows again is restored and the form shows what the owner chose.
const AnnotationDeclaredEgress = "garam.sh/declared-egress"

// keyModelsSince is the release that has a Bot run a model its key is for
// (WS-4).
const keyModelsSince = "0.49.0"

// cloudKeysSince is the release that has a Bot's engine ask a cloud's
// own model API (WS-5).
const cloudKeysSince = "0.70.0"

// RunsCloudKeys answers nil where the daemon has a Bot's engine ask the
// cloud its key is of. One older than cloudKeysSince is ErrUnsupported.
func (c *Client) RunsCloudKeys(ctx context.Context) error {
	return c.requires(ctx, cloudKeysSince)
}

// RunsKeyModels answers nil where the daemon has a Bot run one of the
// models listed beside its key. One older than keyModelsSince is
// ErrUnsupported.
func (c *Client) RunsKeyModels(ctx context.Context) error {
	return c.requires(ctx, keyModelsSince)
}

// declaredEgress answers the hosts the owner declared where bot was
// narrowed, and false where it was not or the record is unreadable.
func declaredEgress(bot declared.Bot) ([]string, bool) {
	raw, ok := bot.Annotations[AnnotationDeclaredEgress]
	if !ok {
		return nil, false
	}
	var hosts []string
	if err := json.Unmarshal([]byte(raw), &hosts); err != nil {
		return nil, false
	}
	return hosts, true
}

// narrowed is the hosts the daemon is to enforce: those declared but not
// denied.
func narrowed(hosts, denied []string) []string {
	out := []string{}
	for _, h := range hosts {
		if !slices.Contains(denied, h) {
			out = append(out, h)
		}
	}
	return out
}

// NarrowEgress has the Bot name declare to the daemon the hosts its
// owner declared less denied, by an update after its current task as
// UpdateBot's, and records the owner's hosts so that a host allowed
// later is declared again. The record stays once made: a Bot that has
// been narrowed is one an organization governs, and UpdateBot keeps it
// narrowed (bot ADR 0083). Each screen target's hosts are narrowed in
// the same edit, by the same denied hosts (bot ADR 0106). A Bot that declares what it would be given is
// left alone, not restarted. The daemon enforces the Bot's declared
// egress when it acquires the workspace, so this is how an
// organization's site-reach deny narrows the network.
func (c *Client) NarrowEgress(ctx context.Context, name string, denied []string) error {
	return c.editObject(ctx, name, nil,
		func(bot Described) bool {
			_, recorded := declaredEgress(bot.object.Bot)
			return recorded && slices.Equal(narrowed(bot.Settings.Environment.Internet, denied), egressOf(bot.object.Spec)) &&
				screenNarrowed(bot.object.Bot, denied)
		},
		func(bot *v1alpha1.Bot) {
			owner, ok := declaredEgress(bot.Bot)
			if !ok {
				owner = egressOf(bot.Spec)
			}
			setEgress(&bot.Bot, owner, narrowed(owner, denied))
			narrowScreenTargets(&bot.Bot, denied)
		})
}

// NarrowSide takes the hosts denied out of what the side Bot name
// declares, stopping it at once where it declares one of them, and
// leaves it stopped: whoever runs it starts it again. It records nothing
// to restore, since a side Bot is declared anew from the Bot it is of.
// The owner's Bot is ErrOwnerConflict, and one that is gone is left.
func (c *Client) NarrowSide(ctx context.Context, name string, denied []string) error {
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
	if bot.sideKind() == "" {
		return ErrOwnerConflict
	}
	declares := egressOf(bot.object.Spec)
	allowed := narrowed(declares, denied)
	if len(allowed) == len(declares) {
		return nil
	}
	if _, err := c.stopped(ctx, bot); err != nil {
		return err
	}
	return c.replaceBot(ctx, name, func(b *v1alpha1.Bot) {
		b.Spec.Permissions.Egress = nil
		for _, host := range allowed {
			b.Spec.Permissions.Egress = append(b.Spec.Permissions.Egress, declared.EgressPermission{Host: host})
		}
	})
}

// Unnarrow has the Bot name declare the hosts its owner declared, for
// its workspace and its screen targets, and drops the records of the
// narrowing, so it is edited as a Bot no organization governs. A Bot
// with no record is left alone.
func (c *Client) Unnarrow(ctx context.Context, name string) error {
	return c.editObject(ctx, name, nil,
		func(bot Described) bool {
			_, egress := bot.object.Annotations[AnnotationDeclaredEgress]
			_, screen := bot.object.Annotations[AnnotationDeclaredScreenEgress]
			return !egress && !screen
		},
		func(bot *v1alpha1.Bot) {
			if owner, ok := declaredEgress(bot.Bot); ok {
				setEgress(&bot.Bot, owner, owner)
			}
			if _, ok := screenOwner(bot.Bot); ok {
				narrowScreenTargets(&bot.Bot, nil)
			}
			delete(bot.Annotations, AnnotationDeclaredEgress)
			delete(bot.Annotations, AnnotationDeclaredScreenEgress)
		})
}

// Halt stops the Bot name at once, leaving one that is stopped as it is.
// A change of the Bot under way starts it again when it is written, so
// Halt lets that change finish, which the stop has it do at once, and
// stops the Bot after it.
func (c *Client) Halt(ctx context.Context, name string) error {
	if err := c.haltNow(ctx, name); err != nil {
		return err
	}
	end, err := c.guard.turn(ctx, name)
	if err != nil {
		return err
	}
	defer end()
	return c.haltNow(ctx, name)
}

// haltNow stops the Bot name at once where it is not stopped.
func (c *Client) haltNow(ctx context.Context, name string) error {
	held, err := c.Describe(ctx, name)
	if err != nil || held.Stopped {
		return err
	}
	_, err = c.Stop(ctx, name, StopNow)
	return err
}

// setEgress declares the hosts want and records the owner's.
func setEgress(bot *declared.Bot, owner, want []string) {
	bot.Spec.Permissions.Egress = nil
	for _, host := range want {
		bot.Spec.Permissions.Egress = append(bot.Spec.Permissions.Egress, declared.EgressPermission{Host: host})
	}
	raw, _ := json.Marshal(owner)
	if bot.Annotations == nil {
		bot.Annotations = map[string]string{}
	}
	bot.Annotations[AnnotationDeclaredEgress] = string(raw)
}

// keepNarrowed writes the owner's hosts of a form onto a Bot that was
// narrowed, declaring of them only those the Bot already declared, so a
// host the organization denied stays out and a host added waits for its
// decision; the next narrowing declares it.
func keepNarrowed(bot *declared.Bot, declaredBefore []string) {
	owner := egressOf(bot.Spec)
	want := []string{}
	for _, h := range owner {
		if slices.Contains(declaredBefore, h) {
			want = append(want, h)
		}
	}
	setEgress(bot, owner, want)
}

// egressOf is the hosts spec declares.
func egressOf(spec declared.BotSpec) []string {
	hosts := []string{}
	for _, e := range spec.Permissions.Egress {
		hosts = append(hosts, e.Host)
	}
	return hosts
}

// AnnotationDeclaredScreenEgress holds the hosts the owner declared for
// each screen target of a Bot an organization has narrowed, by the
// target's kind, and its placement after a slash where it has one (bot
// ADR 0106). The Bot's spec holds the narrowed hosts, which is what the
// daemon enforces.
const AnnotationDeclaredScreenEgress = "garam.sh/declared-screen-egress"

// screenKey names a screen target in the annotation.
func screenKey(t declared.ScreenTarget) string {
	if t.Placement == "" {
		return t.Kind
	}
	return t.Kind + "/" + t.Placement
}

// screenOwner answers the hosts the owner declared for each screen
// target where bot was narrowed, and false where it was not or the
// record is unreadable.
func screenOwner(bot declared.Bot) (map[string][]string, bool) {
	raw, ok := bot.Annotations[AnnotationDeclaredScreenEgress]
	if !ok {
		return nil, false
	}
	var owner map[string][]string
	if err := json.Unmarshal([]byte(raw), &owner); err != nil {
		return nil, false
	}
	return owner, true
}

// screenHostPattern is the grammar of a host a target declares, the one
// interface 1 admits (SCREEN-1), so that a record cannot put into the
// spec a host the declaration would refuse.
var screenHostPattern = regexp.MustCompile(`^([a-z0-9]([-a-z0-9]*[a-z0-9])?\.)*[a-z]([-a-z0-9]*[a-z0-9])?$`)

// maxScreenHosts is the most hosts a target declares (SCREEN-1).
const maxScreenHosts = 64

// cleanedHosts is hosts without a repeat, a host outside the grammar and
// any beyond the most a target declares, in their order.
func cleanedHosts(hosts []string) []string {
	out := []string{}
	for _, h := range hosts {
		if len(h) <= 253 && screenHostPattern.MatchString(h) && !slices.Contains(out, h) && len(out) < maxScreenHosts {
			out = append(out, h)
		}
	}
	return out
}

// ownerHostsOf answers the hosts the owner declared for t. The record
// holds them where bot was narrowed, and it is followed only while the
// target declares nothing the record does not hold: a host written into
// the spec since, by an edit that did not go through the app, shows the
// record is stale, and the spec's hosts are the owner's then.
func ownerHostsOf(owner map[string][]string, recorded bool, t declared.ScreenTarget) []string {
	now := hostsOfTarget(t)
	if recorded {
		if kept, ok := owner[screenKey(t)]; ok {
			kept = cleanedHosts(kept)
			if isSubset(now, kept) {
				return kept
			}
		}
	}
	return now
}

// isSubset is whether every host of part is one of whole.
func isSubset(part, whole []string) bool {
	for _, h := range part {
		if !slices.Contains(whole, h) {
			return false
		}
	}
	return true
}

func hostsOfTarget(t declared.ScreenTarget) []string {
	hosts := []string{}
	for _, h := range t.Hosts {
		hosts = append(hosts, h.Host)
	}
	return hosts
}

// screenHostsOf is the hosts the owner declared for bot's screen
// targets, each once.
func screenHostsOf(bot declared.Bot) []string {
	owner, recorded := screenOwner(bot)
	var all []string
	for _, t := range bot.Spec.ScreenTargets {
		for _, h := range ownerHostsOf(owner, recorded, t) {
			if !slices.Contains(all, h) {
				all = append(all, h)
			}
		}
	}
	return all
}

// screenNarrowed is whether bot's screen targets already declare what
// narrowing by denied would give them and hold exactly the record
// narrowing would write, so a record with a repeat, a host outside the
// grammar or a target the Bot no longer names is written again.
func screenNarrowed(bot declared.Bot, denied []string) bool {
	if len(bot.Spec.ScreenTargets) == 0 {
		return true
	}
	owner, recorded := screenOwner(bot)
	if !recorded {
		return false
	}
	want := map[string][]string{}
	for _, t := range bot.Spec.ScreenTargets {
		hosts := ownerHostsOf(owner, recorded, t)
		if !slices.Equal(narrowed(hosts, denied), hostsOfTarget(t)) {
			return false
		}
		want[screenKey(t)] = hosts
	}
	return maps.EqualFunc(owner, want, slices.Equal[[]string])
}

// narrowScreenTargets declares for each screen target of bot the hosts
// its owner declared less denied, and records the owner's.
func narrowScreenTargets(bot *declared.Bot, denied []string) {
	if len(bot.Spec.ScreenTargets) == 0 {
		return
	}
	owner, recorded := screenOwner(*bot)
	kept := map[string][]string{}
	for i, t := range bot.Spec.ScreenTargets {
		hosts := ownerHostsOf(owner, recorded, t)
		kept[screenKey(t)] = hosts
		bot.Spec.ScreenTargets[i].Hosts = nil
		for _, h := range narrowed(hosts, denied) {
			bot.Spec.ScreenTargets[i].Hosts = append(bot.Spec.ScreenTargets[i].Hosts, declared.EgressPermission{Host: h})
		}
	}
	raw, _ := json.Marshal(kept)
	if bot.Annotations == nil {
		bot.Annotations = map[string]string{}
	}
	bot.Annotations[AnnotationDeclaredScreenEgress] = string(raw)
}

// ForbidToolCalls has the Bot name declare the connectors its organization's
// decision forbids it, in the annotation the daemon reads at each call and
// each round, so that a forbid closes the Bot's session within a round
// (garam ADR 0366). It is no change of the spec: it does not wait for the
// Bot's task or restart it, since the decision is a stop and not a setting.
// A list the Bot already carries is left alone, and an empty one removes
// the annotation. A Bot the app may not write is refused as an update's is.
func (c *Client) ForbidToolCalls(ctx context.Context, name string, connectors []string) error {
	want := forbiddenList(connectors)
	for range 3 {
		before, err := c.Describe(ctx, name)
		if err != nil {
			return err
		}
		if err := before.own(); err != nil {
			return err
		}
		have := before.object.Annotations[v1alpha1.ForbidAnnotation]
		if have == want {
			return nil
		}
		bot := before.object
		bot.Annotations = maps.Clone(bot.Annotations)
		if want == "" {
			delete(bot.Annotations, v1alpha1.ForbidAnnotation)
		} else {
			if bot.Annotations == nil {
				bot.Annotations = map[string]string{}
			}
			bot.Annotations[v1alpha1.ForbidAnnotation] = want
		}
		if _, err = c.Replace(ctx, OfBot(bot), before.Revision); !errors.Is(err, ErrChanged) {
			return err
		}
	}
	return ErrChanged
}

// forbiddenList is connectors as the annotation holds them: once each, sorted, comma separated.
func forbiddenList(connectors []string) string {
	list := slices.Clone(connectors)
	slices.Sort(list)
	return strings.Join(slices.Compact(list), ",")
}

// ScreenSetting is the settings entry of the browser target, which a
// plugin's install declares and the owner turns on and gives hosts
// (bot ADR 0106): whether the target is on, and the hosts the owner
// chose for it. Where an organization has narrowed the Bot, Hosts are
// the owner's and the daemon is declared the narrowed ones.
type ScreenSetting struct {
	Enabled bool     `json:"enabled"`
	Hosts   []string `json:"hosts"`
}

// browserTarget is the index of bot's browser target, or -1.
func browserTarget(spec declared.BotSpec) int {
	return slices.IndexFunc(spec.ScreenTargets, func(t declared.ScreenTarget) bool { return t.Kind == declared.ScreenBrowser })
}

// screenSettingOf is the browser target's entry as the owner set it,
// nil where the Bot declares no browser target.
func screenSettingOf(bot declared.Bot) *ScreenSetting {
	i := browserTarget(bot.Spec)
	if i < 0 {
		return nil
	}
	owner, recorded := screenOwner(bot)
	t := bot.Spec.ScreenTargets[i]
	return &ScreenSetting{Enabled: t.Enabled, Hosts: ownerHostsOf(owner, recorded, t)}
}

// checkScreenHosts refuses a host the declaration would refuse, or
// more than a target declares, so a form is told and not trimmed.
func checkScreenHosts(hosts []string) error {
	if len(hosts) > maxScreenHosts {
		return errorx.Wrap(ErrInvalid, fmt.Sprintf("a screen target declares at most %d hosts", maxScreenHosts))
	}
	for _, h := range hosts {
		if len(h) > 253 || !screenHostPattern.MatchString(h) {
			return errorx.Wrap(ErrInvalid, fmt.Sprintf("%q is not a host a screen target may reach", h))
		}
	}
	return nil
}

// screenBefore is the hosts each screen target of bot declares, by its
// key, before a form is applied.
func screenBefore(bot declared.Bot) map[string][]string {
	out := map[string][]string{}
	for _, t := range bot.Spec.ScreenTargets {
		out[screenKey(t)] = hostsOfTarget(t)
	}
	return out
}

// applyScreen writes the form's browser target onto bot, leaving every
// other target as it was; a nil form changes nothing. Where an
// organization has narrowed the Bot's screen targets, the target
// declares of the owner's hosts only those it declared before, and the
// record keeps the owner's, as keepNarrowed does for egress: a host the
// organization denied stays out, and a host added waits for the next
// narrowing's decision.
func applyScreen(bot *declared.Bot, form *ScreenSetting, before map[string][]string) {
	if form == nil {
		return
	}
	hosts := slices.Clone(form.Hosts)
	if hosts == nil {
		hosts = []string{}
	}
	i := browserTarget(bot.Spec)
	if i < 0 {
		if !form.Enabled && len(hosts) == 0 {
			return
		}
		bot.Spec.ScreenTargets = append(bot.Spec.ScreenTargets, declared.ScreenTarget{Kind: declared.ScreenBrowser})
		i = len(bot.Spec.ScreenTargets) - 1
	}
	owner, recorded := screenOwner(*bot)
	target := &bot.Spec.ScreenTargets[i]
	target.Enabled = form.Enabled
	declare := hosts
	if recorded {
		declare = []string{}
		for _, h := range hosts {
			if slices.Contains(before[screenKey(*target)], h) {
				declare = append(declare, h)
			}
		}
		if owner == nil {
			owner = map[string][]string{}
		}
		owner[screenKey(*target)] = hosts
		raw, _ := json.Marshal(owner)
		bot.Annotations[AnnotationDeclaredScreenEgress] = string(raw)
	}
	target.Hosts = nil
	for _, h := range declare {
		target.Hosts = append(target.Hosts, declared.EgressPermission{Host: h})
	}
}
