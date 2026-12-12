package place

import (
	"encoding/json"
	"fmt"

	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/lib/errorx"
)

// What a Bot of this PC holds that a cluster cannot host, each named
// so the screen can say it and the settings keep it (ADR-0250).
const (
	// NotHostedHub is the hub's tools entry: the hub is this PC's.
	NotHostedHub = "hub"
	// NotHostedTools are the tools entries other than the hub's, whose
	// servers run on this PC.
	NotHostedTools = "tools"
	// NotHostedSecrets are the secrets this PC keeps.
	NotHostedSecrets = "secrets"
	// NotHostedServices are the services this PC's place offers.
	NotHostedServices = "services"
	// NotHostedAccounts are the harness accounts signed in on this PC.
	NotHostedAccounts = "accounts"
	// NotHostedWorkspace is the home workspace's class and file
	// lifetime, which the cluster decides.
	NotHostedWorkspace = "workspace"
)

// ClusterBot is a Bot of this PC as the default cluster would declare
// it, with what the cluster cannot host named.
type ClusterBot struct {
	// Object is the declared object, in the namespace the person's
	// bots take on the default cluster.
	Object json.RawMessage `json:"-"`
	// NotHosted names each part of the bot that stays on this PC, from
	// the NotHosted constants, in a fixed order.
	NotHosted []string `json:"notHosted"`
}

// OnCluster writes the Bot d as the declaration the default cluster
// takes in namespace: who the bot is, its agent and the hosts it may
// reach, and nothing the cluster cannot host. What was left out is in
// NotHosted, never dropped without a word, and the Bot of this PC is
// not changed.
func (d Described) OnCluster(namespace string) (ClusterBot, error) {
	if namespace == "" {
		return ClusterBot{}, errorx.New(errorx.KindInvalidArgument, "the cluster namespace is empty")
	}
	spec := d.object.Spec
	left := []string{}
	note := func(why string, held bool) {
		if held {
			left = append(left, why)
		}
	}
	note(NotHostedHub, declaresHub(spec))
	note(NotHostedTools, hasOtherTools(spec))
	note(NotHostedSecrets, len(spec.Permissions.Secrets) > 0)
	note(NotHostedServices, len(spec.Permissions.Services) > 0)
	note(NotHostedAccounts, len(spec.Agent.Accounts) > 0)
	note(NotHostedWorkspace, len(spec.Workspaces) > 0)

	bot := declared.Bot{
		TypeMeta: metav1.TypeMeta{APIVersion: declared.GroupVersion.String(), Kind: "Bot"},
		Spec: declared.BotSpec{
			Persona: spec.Persona,
			Agent:   spec.Agent,
		},
	}
	bot.Name, bot.Namespace = d.object.Name, namespace
	bot.Spec.Agent.Accounts = nil
	bot.Spec.Permissions.Egress = spec.Permissions.Egress
	body, err := json.Marshal(bot)
	if err != nil {
		return ClusterBot{}, fmt.Errorf("write the Bot for the cluster: %w", err)
	}
	return ClusterBot{Object: body, NotHosted: left}, nil
}

// hasOtherTools reports whether spec declares a tools entry that is not
// the hub's.
func hasOtherTools(spec declared.BotSpec) bool {
	for _, t := range spec.Permissions.Tools {
		if t.Name != HubEntry {
			return true
		}
	}
	return false
}
