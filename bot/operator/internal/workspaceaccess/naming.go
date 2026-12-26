package workspaceaccess

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/harnesscontext"
)

// The labels each workspace carries where its provider keeps labels (ADR 0099 decision 5), which the
// deletion sweep reads back.
const (
	LabelReleaseNamespace = "bot.garam.sh/workspace-release-namespace"
	LabelReleaseName      = "bot.garam.sh/workspace-release-name"
	LabelBotNamespace     = "bot.garam.sh/bot-namespace"
	LabelBotName          = "bot.garam.sh/bot-name"
	LabelBotUID           = "bot.garam.sh/bot-uid"
	LabelAttachment       = "bot.garam.sh/attachment"
)

// Release is the Helm release a connector is installed by.
type Release struct {
	Namespace string
	Name      string
}

// Prefix is what begins the name of every workspace of the release: w and the first 12 hex digits of
// the SHA-256 of <namespace>/<name>, and a hyphen.
func (r Release) Prefix() string {
	return "w" + digest(r.Namespace + "/" + r.Name)[:12] + "-"
}

// workspaceName is the workspace of the Bot's attachment, by the Bot's identity: a Bot made again under
// its name gets a new one (WS-1).
func workspaceName(r Release, bot Bot, uid, attachment string) workspace.Name {
	return workspace.Name(r.Prefix() + digest(bot.Namespace + "/" + bot.Name + "/" + uid + "/" + attachment)[:40])
}

// labelsOf are the labels of the Bot's attachment's workspace.
func labelsOf(r Release, bot Bot, uid, attachment string) map[string]string {
	return map[string]string{
		LabelReleaseNamespace: r.Namespace, LabelReleaseName: r.Name,
		LabelBotNamespace: bot.Namespace, LabelBotName: bot.Name, LabelBotUID: uid, LabelAttachment: attachment,
	}
}

// loopbackNames is what a workspace's NO_PROXY holds: the names of its own host, which a forward proxy
// outside it cannot reach.
const loopbackNames = "127.0.0.1,localhost,::1"

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// specOf is the interface 3 spec of a workspace of resources for the Bot's harness at place: the harness's
// image, interface 2's port, and the egress the place gives that provider's workspaces (WS-1). Where the
// provider serves gateway hosts and the place names its gateway's proxy, the workspace reaches
// the place's gateway hosts through that proxy alone: its HTTPS_PROXY names it, and NO_PROXY holds the
// loopback names alone, which the workspace reaches directly and the proxy cannot (the adapter's own
// listener for its harness is one). No other name is in it, since a name the workspace reaches
// directly it cannot reach at all.
func specOf(image, harness string, resources workspace.Resources, place Place, caps workspace.Capabilities) workspace.Spec {
	spec := workspace.Spec{
		Image:     image,
		Resources: resources,
		Ports:     []uint16{agent.Port},
		Egress:    slices.Clone(place.Egress),
	}
	env := map[string]string{}
	// Another harness reads no context, so its workspace is not replaced for one.
	if place.HarnessContext != "" && harness == harnesscontext.Harness {
		env[harnesscontext.Variable] = place.HarnessContext
	}
	if caps.GatewayHosts && place.GatewayProxyURL != "" {
		spec.GatewayHosts = slices.Clone(place.GatewayHosts)
		env["HTTPS_PROXY"], env["https_proxy"] = place.GatewayProxyURL, place.GatewayProxyURL
		env["NO_PROXY"], env["no_proxy"] = loopbackNames, loopbackNames
	}
	if len(env) > 0 {
		spec.Env = env
	}

	return spec
}

// WorkspaceOf answers the name of the workspace of a Bot's attachment this release makes, and the
// labels it carries where its provider keeps labels, for a reader outside this package that must find
// that workspace and no other: the live channel (operator ADR 0117).
func WorkspaceOf(r Release, bot Bot, uid, attachment string) (string, map[string]string) {
	return string(workspaceName(r, bot, uid, attachment)), labelsOf(r, bot, uid, attachment)
}
