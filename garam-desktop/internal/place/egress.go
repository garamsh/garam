package place

import (
	"context"
	"encoding/json"
	"slices"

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
// UpdateBot's. With none denied the Bot declares the owner's hosts
// again. A Bot that declares what it would be given is left alone, not
// restarted. The daemon enforces the Bot's declared egress when it
// acquires the workspace, so this is how an organization's site-reach
// deny narrows the network (bot ADR 0083).
func (c *Client) NarrowEgress(ctx context.Context, name string, denied []string) error {
	return c.editObject(ctx, name, nil,
		func(bot Described) bool {
			want := narrowed(bot.Settings.Environment.Internet, denied)
			return slices.Equal(want, egressOf(bot.object.Spec)) && narrowRecorded(bot.object, denied)
		},
		func(bot *declared.Bot) {
			owner, ok := declaredEgress(*bot)
			if !ok {
				owner = egressOf(bot.Spec)
			}
			want := narrowed(owner, denied)
			bot.Spec.Permissions.Egress = nil
			for _, host := range want {
				bot.Spec.Permissions.Egress = append(bot.Spec.Permissions.Egress, declared.EgressPermission{Host: host})
			}
			if slices.Equal(want, owner) {
				delete(bot.Annotations, AnnotationDeclaredEgress)
				return
			}
			raw, _ := json.Marshal(owner)
			if bot.Annotations == nil {
				bot.Annotations = map[string]string{}
			}
			bot.Annotations[AnnotationDeclaredEgress] = string(raw)
		})
}

// narrowRecorded says the record of the owner's hosts is as narrowing
// by denied would leave it: present where a declared host is denied,
// absent where none is.
func narrowRecorded(bot declared.Bot, denied []string) bool {
	owner, ok := declaredEgress(bot)
	if !ok {
		owner = egressOf(bot.Spec)
	}
	return ok == !slices.Equal(narrowed(owner, denied), owner)
}

// egressOf is the hosts spec declares.
func egressOf(spec declared.BotSpec) []string {
	hosts := []string{}
	for _, e := range spec.Permissions.Egress {
		hosts = append(hosts, e.Host)
	}
	return hosts
}
