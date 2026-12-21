package place

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

// AnnotationDeclaredEgress holds the hosts the owner declared for a Bot
// whose declared egress an organization has narrowed (bot ADR 0083). The
// Bot's spec holds the narrowed hosts, which is what the daemon enforces,
// and the annotation keeps the rest so that a host the organization
// allows again is restored and the form shows what the owner chose.
const AnnotationDeclaredEgress = "garam.sh/declared-egress"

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
			_, recorded := declaredEgress(bot.object)
			return recorded && slices.Equal(narrowed(bot.Settings.Environment.Internet, denied), egressOf(bot.object.Spec)) &&
				screenNarrowed(bot.object, denied)
		},
		func(bot *declared.Bot) {
			owner, ok := declaredEgress(*bot)
			if !ok {
				owner = egressOf(bot.Spec)
			}
			setEgress(bot, owner, narrowed(owner, denied))
			narrowScreenTargets(bot, denied)
		})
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
