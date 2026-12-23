package daemon

import (
	"slices"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// ClaudeSubscriptionHosts are the destinations a Claude Code that signs in with a subscription
// reaches. A Machine of such a bot has exactly these on its destination list and no secret bound to
// any of them, so its egress gateway tunnels them without interception (bot ADR 0077, garamsh/garam#2733).
var ClaudeSubscriptionHosts = []string{"api.anthropic.com:443", "claude.ai:443", "console.anthropic.com:443", "platform.claude.com:443"}

// gatewayHostsOf is the destination list a bot's workspace is made with: the subscription hosts for a
// claude-code bot that signs in with a subscription, at a provider that serves a destination list, and
// none otherwise. A bot on an API key reaches its model through the LLM gateway and has no direct path
// to Anthropic.
func gatewayHostsOf(bot AccessBot, caps workspace.Capabilities) []string {
	if bot.Harness != hostworkspace.ClaudeHarness || bot.AuthKind != v1alpha1.AuthKindSubscription || !caps.GatewayHosts {
		return nil
	}

	return slices.Clone(ClaudeSubscriptionHosts)
}
