package conformance

import (
	"fmt"
	"strings"
)

// Case is one object the suite admits or refuses.
type Case struct {
	// Requirement is the identifier of the requirement in ../README.md the case tests.
	Requirement string
	// Name says what the case holds.
	Name string
	// Manifest is the object, as a YAML document.
	Manifest string
	// Admit is whether the spec admits the object.
	Admit bool
	// WantSpec, when set, is the admitted spec as JSON.
	WantSpec string
}

const header = "apiVersion: bot.garam.sh/v1alpha1\n"

// bot returns a Bot named mira whose spec is the minimal one with extra appended, extra being YAML
// lines indented under spec.
func bot(extra string) string {
	return header + `kind: Bot
metadata: {name: mira}
spec:
  persona: {role: Game Lead}
  agent: {harness: claude-code}
` + extra
}

// secrets returns a Bot whose permissions name the one secret reference ref.
func secrets(ref string) string {
	return bot("  permissions: {secrets: [\"" + ref + "\"]}\n")
}

// tool returns a Bot whose permissions name the one tool entry, a YAML flow-mapping body, and the
// secret reference deploy-key/token.
func tool(entry string) string {
	return bot("  permissions: {secrets: [deploy-key/token], tools: [{name: deploy, " + entry + "}]}\n")
}

// model returns a Bot whose agent names the model name.
func model(name string) string {
	return strings.Replace(bot(""), "{harness: claude-code}", "{harness: claude-code, model: \""+name+"\"}", 1)
}

// agent returns a Bot whose agent is the flow-mapping body.
func agent(body string) string {
	return strings.Replace(bot(""), "{harness: claude-code}", "{harness: codex, "+body+"}", 1)
}

// service returns a Bot whose permissions name the one service entry, a YAML flow-mapping body.
func service(entry string) string {
	return bot("  permissions: {services: [{" + entry + "}]}\n")
}

// federated is a federated credential every TOOL-1 case that changes another field starts from.
const federated = "federated: {tokenURL: \"https://sts.example.com/v1/token\", audience: sts.example.com, scope: \"repo:read deploy\"}"

// metadata returns the minimal Bot with fields, a YAML flow-mapping body, added to its metadata.
func metadata(fields string) string {
	return strings.Replace(bot(""), "{name: mira}", "{name: mira, "+fields+"}", 1)
}

// workspace returns a Workspace named neocity-main whose spec is spec, a YAML flow mapping.
func workspace(spec string) string {
	return header + "kind: Workspace\nmetadata: {name: neocity-main}\nspec: " + spec + "\n"
}

// Cases returns every case of the suite.
func Cases() []Case {
	return []Case{
		{Requirement: "SCH-1", Name: "a minimal Bot is admitted", Manifest: bot(""), Admit: true},
		{Requirement: "SCH-1", Name: "a Bot with every field is admitted", Admit: true, Manifest: strings.Replace(bot(`  workspaces:
  - {name: main, ref: {name: neocity-main, access: SharedRead}}
  - {name: scratch, template: {lifetime: Session}}
  permissions:
    tools: [{name: git}, {name: shell}]
    secrets: [deploy-key/ssh]
    egress: [{host: github.com}, {host: api.github.com}]
  placement: Shared
`), "{role: Game Lead}", `{role: Game Lead, instructions: "Lead the game team."}`, 1)},
		{Requirement: "SCH-1", Name: "a Workspace is admitted", Admit: true, Manifest: workspace("{}")},

		{Requirement: "SCH-2", Name: "another version of the group is refused",
			Manifest: strings.Replace(bot(""), "v1alpha1", "v1", 1)},
		{Requirement: "SCH-2", Name: "a kind the spec does not declare is refused",
			Manifest: strings.Replace(bot(""), "kind: Bot", "kind: Agent", 1)},
		{Requirement: "SCH-2", Name: "a WorkspaceClass, a kind release 0.18.0 removed, is refused",
			Manifest: header + "kind: WorkspaceClass\nmetadata: {name: small}\nspec: {provider: agent-sandbox, resources: {cpu: 2, memory: 4Gi, disk: 20Gi}}\n"},
		{Requirement: "SCH-2", Name: "a BotPool, a kind release 0.18.0 removed, is refused",
			Manifest: header + "kind: BotPool\nmetadata: {name: game-team}\nspec: {maxBotsPerPod: 50}\n"},

		{Requirement: "SCH-3", Name: "an unknown field in spec is refused", Manifest: bot("  triggers: [mail]\n")},
		{Requirement: "SCH-3", Name: "an unknown field in a nested object is refused",
			Manifest: bot("  workspaces: [{name: main, ref: {name: neocity-main, mode: rw}}]\n")},
		{Requirement: "SCH-3", Name: "a template's class, removed in release 0.18.0, is refused",
			Manifest: bot("  workspaces: [{name: main, template: {class: small, lifetime: Bot}}]\n")},
		{Requirement: "SCH-3", Name: "a Workspace's class, removed in release 0.18.0, is refused", Manifest: workspace("{class: small}")},
		{Requirement: "SCH-3", Name: "a Bot's pool, removed in release 0.18.0, is refused", Manifest: bot("  pool: game-team\n")},

		{Requirement: "SCH-4", Name: "a Bot without persona.role is refused",
			Manifest: strings.Replace(bot(""), "{role: Game Lead}", "{instructions: x}", 1)},
		{Requirement: "SCH-4", Name: "a Bot without agent is refused",
			Manifest: strings.Replace(bot(""), "  agent: {harness: claude-code}\n", "", 1)},
		{Requirement: "SCH-4", Name: "a harness that is not a DNS label is refused",
			Manifest: strings.Replace(bot(""), "claude-code", "Claude_Code", 1)},
		{Requirement: "SCH-4", Name: "a placement outside its enum is refused", Manifest: bot("  placement: Anywhere\n")},
		{Requirement: "SCH-4", Name: "an attachment with both ref and template is refused",
			Manifest: bot("  workspaces: [{name: main, ref: {name: neocity-main}, template: {lifetime: Bot}}]\n")},
		{Requirement: "SCH-4", Name: "an attachment with neither ref nor template is refused",
			Manifest: bot("  workspaces: [{name: main}]\n")},
		{Requirement: "SCH-4", Name: "two attachments of one name are refused",
			Manifest: bot("  workspaces: [{name: main, ref: {name: a}}, {name: main, ref: {name: b}}]\n")},
		{Requirement: "SCH-4", Name: "a tool named twice is refused", Manifest: bot("  permissions: {tools: [{name: git}, {name: git}]}\n")},
		{Requirement: "SCH-4", Name: "a host named twice is refused",
			Manifest: bot("  permissions: {egress: [{host: github.com}, {host: github.com}]}\n")},
		{Requirement: "SCH-4", Name: "an egress host that is an IP address is refused",
			Manifest: bot("  permissions: {egress: [{host: 10.0.0.1}]}\n")},
		{Requirement: "SCH-4", Name: "a Dedicated bot is admitted", Admit: true,
			Manifest: bot("  placement: Dedicated\n")},
		{Requirement: "SCH-4", Name: "a template lifetime outside its enum is refused",
			Manifest: bot("  workspaces: [{name: main, template: {lifetime: Forever}}]\n")},
		{Requirement: "SCH-4", Name: "a resource that is not a quantity is refused",
			Manifest: workspace("{resources: {cpu: two}}")},
		{Requirement: "SCH-4", Name: "an object whose name is not a DNS subdomain is refused",
			Manifest: strings.Replace(bot(""), "{name: mira}", "{name: Mira}", 1)},
		{Requirement: "SCH-4", Name: "a label value with a space is refused", Manifest: metadata("labels: {team: \"a b\"}")},
		{Requirement: "SCH-4", Name: "an invalid label key is refused", Manifest: metadata("labels: {\"-x/\": a}")},
		{Requirement: "SCH-4", Name: "an invalid annotation key is refused", Manifest: metadata("annotations: {\"-x/\": a}")},
		{Requirement: "SCH-4", Name: "an invalid finalizer is refused", Manifest: metadata("finalizers: [\"bad finalizer\"]")},
		{Requirement: "SCH-4", Name: "a resourceVersion on a create is refused", Manifest: metadata("resourceVersion: \"7\"")},
		{Requirement: "SCH-4", Name: "valid labels, annotations and finalizers are admitted", Admit: true,
			Manifest: metadata("labels: {team: game}, annotations: {example.com/note: x}, finalizers: [example.com/keep]")},

		{Requirement: "SCH-5", Name: "placement defaults to Shared and access to Exclusive", Admit: true,
			Manifest: bot("  workspaces: [{name: main, ref: {name: neocity-main}}]\n"),
			WantSpec: `{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"},` +
				`"workspaces":[{"name":"main","ref":{"name":"neocity-main","access":"Exclusive"}}],"placement":"Shared"}`},

		{Requirement: "SCH-6", Name: "a status in the declaration is admitted and not taken", Admit: true,
			Manifest: bot("") + "status: {observedGeneration: 7}\n"},
		{Requirement: "SCH-6", Name: "a status whose fields are named but mistyped is admitted and not taken", Admit: true,
			Manifest: bot("") + "status: {observedGeneration: \"x\", conditions: [{type: Running, status: 7}]}\n"},
		{Requirement: "SCH-6", Name: "a status with an unknown field is refused",
			Manifest: bot("") + "status: {junk: 1}\n"},
		{Requirement: "SCH-6", Name: "a condition with an unknown field is refused",
			Manifest: bot("") + "status: {conditions: [{type: Running, junk: 1}]}\n"},

		{Requirement: "IMG-1", Name: "a Bot naming an image is refused",
			Manifest: strings.Replace(bot(""), "{harness: claude-code}", "{harness: claude-code, image: example.com/agent:1}", 1)},

		{Requirement: "SEC-1", Name: "a reference of a name and a key is admitted", Manifest: secrets("deploy-key/ssh"), Admit: true},
		{Requirement: "SEC-1", Name: "a dotted name and a dotted key are admitted",
			Manifest: secrets("deploy.keys/id_ed25519.pub"), Admit: true},
		{Requirement: "SEC-1", Name: "a reference without a key is refused", Manifest: secrets("deploy-key")},
		{Requirement: "SEC-1", Name: "a reference naming a namespace is refused", Manifest: secrets("other-team/deploy-key/ssh")},
		{Requirement: "SEC-1", Name: "a name that is not a DNS subdomain is refused", Manifest: secrets("Deploy-Key/ssh")},
		{Requirement: "SEC-1", Name: "the key . is refused", Manifest: secrets("deploy-key/.")},
		{Requirement: "SEC-1", Name: "the key .. is refused", Manifest: secrets("deploy-key/..")},
		{Requirement: "SEC-1", Name: "a name over 253 characters is refused",
			Manifest: secrets(strings.Repeat("a", 254) + "/ssh")},
		{Requirement: "SEC-1", Name: "a key over 253 characters is refused",
			Manifest: secrets("deploy-key/" + strings.Repeat("k", 254))},

		{Requirement: "TOOL-1", Name: "a tool by secretRef is admitted", Admit: true,
			Manifest: tool("server: \"https://mcp.example.com/deploy\", secretRef: deploy-key/token")},
		{Requirement: "TOOL-1", Name: "a federated tool is admitted", Admit: true,
			Manifest: tool("server: \"https://mcp.example.com:8443/mcp\", " + federated)},
		{Requirement: "TOOL-1", Name: "a tool with no credential, the controller mode, is admitted", Admit: true,
			Manifest: tool("server: \"https://mcp.example.com/deploy\"")},
		{Requirement: "TOOL-1", Name: "a tool named alone is admitted", Admit: true,
			Manifest: bot("  permissions: {tools: [{name: deploy}]}\n")},
		{Requirement: "TOOL-1", Name: "a secretRef outside permissions.secrets is refused",
			Manifest: tool("server: \"https://mcp.example.com/deploy\", secretRef: other-key/token")},
		{Requirement: "TOOL-1", Name: "a secretRef with no permissions.secrets is refused",
			Manifest: bot("  permissions: {tools: [{name: deploy, server: \"https://mcp.example.com\", secretRef: deploy-key/token}]}\n")},
		{Requirement: "TOOL-1", Name: "a tool with both credentials is refused",
			Manifest: tool("server: \"https://mcp.example.com/deploy\", secretRef: deploy-key/token, " + federated)},
		{Requirement: "TOOL-1", Name: "a secretRef with no server is refused", Manifest: tool("secretRef: deploy-key/token")},
		{Requirement: "TOOL-1", Name: "a federated tool with no server is refused", Manifest: tool(federated)},
		{Requirement: "TOOL-1", Name: "a server that is not https is refused",
			Manifest: tool("server: \"http://mcp.example.com/deploy\", secretRef: deploy-key/token")},
		{Requirement: "TOOL-1", Name: "a server with a query is refused",
			Manifest: tool("server: \"https://mcp.example.com/deploy?key=x\", secretRef: deploy-key/token")},
		{Requirement: "TOOL-1", Name: "a server at an IP literal is refused",
			Manifest: tool("server: \"https://10.0.0.7/mcp\", secretRef: deploy-key/token")},
		{Requirement: "TOOL-1", Name: "a server at an IPv6 literal is refused",
			Manifest: tool("server: \"https://[::1]/mcp\", secretRef: deploy-key/token")},
		{Requirement: "TOOL-1", Name: "a server whose host has an empty label is refused",
			Manifest: tool("server: \"https://mcp..example.com/mcp\", secretRef: deploy-key/token")},
		{Requirement: "TOOL-1", Name: "a server on port 0 is refused",
			Manifest: tool("server: \"https://mcp.example.com:0/mcp\", secretRef: deploy-key/token")},
		{Requirement: "TOOL-1", Name: "a server on port 65536 is refused",
			Manifest: tool("server: \"https://mcp.example.com:65536/mcp\", secretRef: deploy-key/token")},
		{Requirement: "TOOL-1", Name: "a server at localhost is refused",
			Manifest: tool("server: \"https://localhost:8443/mcp\", secretRef: deploy-key/token")},
		{Requirement: "TOOL-1", Name: "a server below localhost is refused",
			Manifest: tool("server: \"https://mcp.localhost/mcp\", secretRef: deploy-key/token")},
		{Requirement: "TOOL-1", Name: "a server at a cluster Service is refused",
			Manifest: tool("server: \"https://mcp.tools.svc/mcp\", secretRef: deploy-key/token")},
		{Requirement: "TOOL-1", Name: "a server below cluster.local is refused",
			Manifest: tool("server: \"https://mcp.tools.svc.cluster.local/mcp\", secretRef: deploy-key/token")},
		{Requirement: "TOOL-1", Name: "a server below internal is refused",
			Manifest: tool("server: \"https://metadata.google.internal/computeMetadata\", secretRef: deploy-key/token")},
		{Requirement: "TOOL-1", Name: "a token URL at a cluster Service is refused",
			Manifest: tool("server: \"https://mcp.example.com\", federated: {tokenURL: \"https://sts.kube-system.svc/token\", audience: sts.example.com}")},
		{Requirement: "TOOL-1", Name: "a host only ending in those letters is admitted", Admit: true,
			Manifest: tool("server: \"https://mcpsvc.example.com/localhost/internal\", secretRef: deploy-key/token")},
		{Requirement: "TOOL-1", Name: "a server on port 65535 is admitted", Admit: true,
			Manifest: tool("server: \"https://mcp.example.com:65535/mcp\", secretRef: deploy-key/token")},
		{Requirement: "TOOL-1", Name: "a token URL at an IP literal is refused",
			Manifest: tool("server: \"https://mcp.example.com\", federated: {tokenURL: \"https://192.168.1.4/token\", audience: sts.example.com}")},
		{Requirement: "TOOL-1", Name: "a second tool's secretRef outside permissions.secrets is refused",
			Manifest: bot("  permissions:\n    secrets: [deploy-key/token]\n    tools:\n" +
				"    - {name: deploy, server: \"https://mcp.example.com/deploy\", secretRef: deploy-key/token}\n" +
				"    - {name: search, server: \"https://mcp.example.com/search\", secretRef: other-key/token}\n")},
		{Requirement: "TOOL-1", Name: "a server with credentials is refused",
			Manifest: tool("server: \"https://user:secret@mcp.example.com/deploy\", secretRef: deploy-key/token")},
		{Requirement: "TOOL-1", Name: "a federated credential with no token URL is refused",
			Manifest: tool("server: \"https://mcp.example.com\", federated: {audience: sts.example.com}")},
		{Requirement: "TOOL-1", Name: "a federated credential with no audience is refused",
			Manifest: tool("server: \"https://mcp.example.com\", federated: {tokenURL: \"https://sts.example.com/token\"}")},
		{Requirement: "TOOL-1", Name: "an audience with a space is refused",
			Manifest: tool("server: \"https://mcp.example.com\", federated: {tokenURL: \"https://sts.example.com/token\", audience: \"a b\"}")},
		{Requirement: "TOOL-1", Name: "a scope with a quote is refused",
			Manifest: tool("server: \"https://mcp.example.com\", federated: {tokenURL: \"https://sts.example.com/token\", audience: a, scope: \"repo\\\"\"}")},

		{Requirement: "SVC-1", Name: "a codehub service is admitted", Admit: true,
			Manifest: service("name: codehub, server: \"https://codehub.example.com\", audience: codehub.example.com, scope: [\"repo:read\"]")},
		{Requirement: "SVC-1", Name: "a service of no name in the release is refused",
			Manifest: service("name: gitea, server: \"https://codehub.example.com\", audience: codehub.example.com, scope: [\"repo:read\"]")},
		{Requirement: "SVC-1", Name: "a service with no server is refused", Manifest: service("name: codehub, audience: codehub.example.com, scope: [\"repo:read\"]")},
		{Requirement: "SVC-1", Name: "a service with no audience is refused", Manifest: service("name: codehub, server: \"https://codehub.example.com\", scope: [\"repo:read\"]")},
		{Requirement: "SVC-1", Name: "a service server that is not https is refused",
			Manifest: service("name: codehub, server: \"http://codehub.example.com\", audience: codehub.example.com, scope: [\"repo:read\"]")},
		{Requirement: "SVC-1", Name: "a service server at a cluster Service is refused",
			Manifest: service("name: codehub, server: \"https://codehub.tools.svc\", audience: codehub.example.com, scope: [\"repo:read\"]")},
		{Requirement: "SVC-1", Name: "a service named twice is refused",
			Manifest: bot("  permissions:\n    services:\n" +
				"    - {name: codehub, server: \"https://codehub.example.com\", audience: codehub.example.com, scope: [\"repo:read\"]}\n" +
				"    - {name: codehub, server: \"https://other.example.com\", audience: other.example.com, scope: [\"repo:read\"]}\n")},
		{Requirement: "SVC-1", Name: "a service with no scope is refused",
			Manifest: service("name: codehub, server: \"https://codehub.example.com\", audience: codehub.example.com")},
		{Requirement: "SVC-1", Name: "a scope of two tokens is admitted", Admit: true,
			Manifest: service("name: codehub, server: \"https://codehub.example.com\", audience: codehub.example.com, scope: [\"repo:read\", \"repo:write\"]")},
		{Requirement: "SVC-1", Name: "a service with an empty scope is refused",
			Manifest: service("name: codehub, server: \"https://codehub.example.com\", audience: codehub.example.com, scope: []")},
		{Requirement: "SVC-1", Name: "a scope token named twice is refused",
			Manifest: service("name: codehub, server: \"https://codehub.example.com\", audience: codehub.example.com, scope: [\"repo:read\", \"repo:read\"]")},
		{Requirement: "SVC-1", Name: "a scope token with a space is refused",
			Manifest: service("name: codehub, server: \"https://codehub.example.com\", audience: codehub.example.com, scope: [\"repo:read repo:write\"]")},
		{Requirement: "SVC-1", Name: "a scope of 33 tokens is refused",
			Manifest: service("name: codehub, server: \"https://codehub.example.com\", audience: codehub.example.com, scope: [" + scopeTokens(33) + "]")},
		{Requirement: "SVC-1", Name: "a scope of 32 tokens is admitted", Admit: true,
			Manifest: service("name: codehub, server: \"https://codehub.example.com\", audience: codehub.example.com, scope: [" + scopeTokens(32) + "]")},
		{Requirement: "SVC-1", Name: "an audience with a space is refused",
			Manifest: service("name: codehub, server: \"https://codehub.example.com\", audience: \"a b\", scope: [\"repo:read\"]")},

		{Requirement: "MODEL-1", Name: "a Bot naming a model is admitted", Admit: true, Manifest: model("claude-opus-5-5")},
		{Requirement: "MODEL-1", Name: "a model with a gateway's provider prefix is admitted", Admit: true, Manifest: model("anthropic/claude-sonnet-5-5")},
		{Requirement: "MODEL-1", Name: "a model with a space is refused", Manifest: model("claude opus")},
		{Requirement: "MODEL-1", Name: "a model of more than 128 characters is refused", Manifest: model(strings.Repeat("m", 129))},

		{Requirement: "WMODEL-1", Name: "a Bot naming a worker model is admitted", Admit: true, Manifest: agent("workerModel: claude-haiku-5-5")},
		{Requirement: "WMODEL-1", Name: "a worker model with a space is refused", Manifest: agent("workerModel: \"claude haiku\"")},
		{Requirement: "WMODEL-1", Name: "a worker model of more than 128 characters is refused", Manifest: agent("workerModel: " + strings.Repeat("m", 129))},

		{Requirement: "AUTH-1", Name: "a Bot declaring a subscription is admitted", Admit: true, Manifest: agent("auth: subscription")},
		{Requirement: "AUTH-1", Name: "a Bot declaring an API key is admitted", Admit: true, Manifest: agent("auth: apiKey")},
		{Requirement: "AUTH-1", Name: "an auth that is neither is refused", Manifest: agent("auth: password")},

		{Requirement: "ACCT-1", Name: "a Bot naming its accounts is admitted", Admit: true, Manifest: agent("accounts: [default, a1b2c3]")},
		{Requirement: "ACCT-1", Name: "an account id with a space is refused", Manifest: agent("accounts: [\"a b\"]")},
		{Requirement: "ACCT-1", Name: "more than 16 accounts are refused", Manifest: agent("accounts: [" + strings.TrimSuffix(strings.Repeat("a, ", 17), ", ") + "]")},
		{Requirement: "ACCT-2", Name: "a Bot allowing paid keys is admitted", Admit: true, Manifest: agent("paidKeys: true")},
		{Requirement: "ACCT-2", Name: "paidKeys that is no boolean is refused", Manifest: agent("paidKeys: \"yes\"")},

		{Requirement: "CONF-1", Name: "a confined Bot that names its hosts is admitted", Admit: true,
			Manifest: agent("confined: true") + "  permissions: {egress: [{host: api.anthropic.com}]}\n"},
		{Requirement: "CONF-1", Name: "a confined Bot that names no host is admitted", Admit: true, Manifest: agent("confined: true")},
		{Requirement: "CONF-1", Name: "a confined Bot whose egress is empty is admitted", Admit: true,
			Manifest: agent("confined: true") + "  permissions: {egress: []}\n"},
		{Requirement: "CONF-1", Name: "a confined Bot with a screen is refused",
			Manifest: agent("confined: true") + "  permissions: {egress: [{host: api.anthropic.com}]}\n  screenTargets:\n  - {kind: browser, enabled: true}\n"},
		{Requirement: "CONF-1", Name: "a Bot that is not confined and names no host is admitted", Admit: true, Manifest: agent("confined: false")},

		{Requirement: "START-1", Name: "a Bot naming a workspace start is admitted", Admit: true, Manifest: bot("  workspaceStart: \"2026-12-15T01:02:03Z\"\n")},
		{Requirement: "START-1", Name: "a workspace start that is no time is refused", Manifest: bot("  workspaceStart: soon\n")},

		{Requirement: "PAUSE-1", Name: "a Bot naming a stop is admitted with it", Admit: true, Manifest: bot("  workspaceStop: \"2027-01-01T01:02:03Z\"\n"),
			WantSpec: `{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"},"placement":"Shared","workspaceStop":"2027-01-01T01:02:03Z"}`},
		{Requirement: "PAUSE-1", Name: "a Bot naming a stop and a later start is admitted with both", Admit: true,
			Manifest: bot("  workspaceStop: \"2027-01-01T01:02:03Z\"\n  workspaceStart: \"2027-01-01T01:02:04Z\"\n")},
		{Requirement: "PAUSE-1", Name: "a stop that is no time is refused", Manifest: bot("  workspaceStop: now\n")},
		{Requirement: "WORK-1", Name: "a Bot that works for another as a worker is admitted", Admit: true, Manifest: bot("  worksFor: {bot: ada, as: Worker}\n")},
		{Requirement: "WORK-1", Name: "a Bot that works for another as a chat is admitted", Admit: true, Manifest: bot("  worksFor: {bot: ada, as: Chat}\n")},
		{Requirement: "WORK-1", Name: "a Bot that works for another as something else is refused", Manifest: bot("  worksFor: {bot: ada, as: Helper}\n")},
		{Requirement: "WORK-1", Name: "a Bot that works for no named Bot is refused", Manifest: bot("  worksFor: {as: Worker}\n")},
		{Requirement: "WORK-1", Name: "a Bot that works for another as nothing is refused", Manifest: bot("  worksFor: {bot: ada}\n")},

		{Requirement: "SCREEN-1", Name: "a Bot naming a browser and a desktop target is admitted", Admit: true,
			Manifest: bot("  screenTargets:\n  - {kind: browser, hosts: [{host: example.com}, {host: docs.example.com}], enabled: true}\n  - {kind: desktop, placement: virtual, enabled: false}\n")},
		{Requirement: "SCREEN-1", Name: "a target with no hosts is admitted", Admit: true, Manifest: bot("  screenTargets:\n  - {kind: browser, enabled: true}\n")},
		{Requirement: "SCREEN-1", Name: "a kind the release does not name is refused", Manifest: bot("  screenTargets:\n  - {kind: watch, enabled: true}\n")},
		{Requirement: "SCREEN-1", Name: "a placement on a browser is refused", Manifest: bot("  screenTargets:\n  - {kind: browser, placement: virtual, enabled: true}\n")},
		{Requirement: "SCREEN-1", Name: "a desktop with no placement is refused", Manifest: bot("  screenTargets:\n  - {kind: desktop, enabled: true}\n")},
		{Requirement: "SCREEN-1", Name: "a bare star host is refused", Manifest: bot("  screenTargets:\n  - {kind: browser, hosts: [{host: \"*\"}], enabled: true}\n")},
		{Requirement: "SCREEN-1", Name: "an IP literal host is refused", Manifest: bot("  screenTargets:\n  - {kind: browser, hosts: [{host: 10.0.0.1}], enabled: true}\n")},
		{Requirement: "SCREEN-1", Name: "a host named twice in one target is refused", Manifest: bot("  screenTargets:\n  - {kind: browser, hosts: [{host: example.com}, {host: example.com}], enabled: true}\n")},
		{Requirement: "SCREEN-1", Name: "a kind and placement named twice is refused", Manifest: bot("  screenTargets:\n  - {kind: browser, enabled: true}\n  - {kind: browser, enabled: false}\n")},
		{Requirement: "SCREEN-1", Name: "a target that does not say whether it is on is refused", Manifest: bot("  screenTargets:\n  - {kind: browser}\n")},
		{Requirement: "SCREEN-1", Name: "more than 64 hosts are refused", Manifest: bot("  screenTargets:\n  - kind: browser\n    enabled: true\n    hosts:\n" + strings.Repeat("    - {host: example.com}\n", 1) + hostsBeyond64())},

		{Requirement: "RES-1", Name: "a template with no resources is admitted", Admit: true,
			Manifest: bot("  workspaces: [{name: main, template: {lifetime: Bot}}]\n")},
		{Requirement: "RES-1", Name: "a template's resources are kept as declared, one left out staying out", Admit: true,
			Manifest: bot("  workspaces: [{name: main, template: {lifetime: Bot, resources: {cpu: \"2\", disk: 20Gi}}}]\n"),
			WantSpec: `{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"},"placement":"Shared","workspaces":[{"name":"main","template":{"lifetime":"Bot","resources":{"cpu":"2","disk":"20Gi"}}}]}`},
		{Requirement: "RES-1", Name: "a Workspace with resources is admitted", Admit: true,
			Manifest: workspace("{resources: {cpu: 2, memory: 4Gi, disk: 20Gi}}")},
		{Requirement: "RES-1", Name: "a zero resource of a template is refused",
			Manifest: bot("  workspaces: [{name: main, template: {lifetime: Bot, resources: {disk: 0}}}]\n")},
		{Requirement: "RES-1", Name: "a zero resource of a Workspace, written as text, is refused",
			Manifest: workspace("{resources: {cpu: \"0\"}}")},
		{Requirement: "RES-1", Name: "a negative resource of a template is refused",
			Manifest: bot("  workspaces: [{name: main, template: {lifetime: Bot, resources: {memory: -1Gi}}}]\n")},
		{Requirement: "RES-1", Name: "a resource the release does not name is refused",
			Manifest: bot("  workspaces: [{name: main, template: {lifetime: Bot, resources: {gpu: 1}}}]\n")},

		{Requirement: "INET-1", Name: "a Bot open to the internet is admitted", Admit: true,
			Manifest: bot("  permissions: {internet: Open, egress: [{host: github.com}]}\n")},
		{Requirement: "INET-1", Name: "Listed with no egress is admitted and kept", Admit: true,
			Manifest: bot("  permissions: {internet: Listed}\n"),
			WantSpec: `{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"},"placement":"Shared","permissions":{"internet":"Listed"}}`},
		{Requirement: "INET-1", Name: "an absent internet stays absent", Admit: true,
			Manifest: bot("  permissions: {egress: [{host: github.com}]}\n"),
			WantSpec: `{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"},"placement":"Shared","permissions":{"egress":[{"host":"github.com"}]}}`},
		{Requirement: "INET-1", Name: "an internet outside its enum is refused",
			Manifest: bot("  permissions: {internet: Closed}\n")},
		{Requirement: "INET-1", Name: "a confined Bot open to the internet is refused",
			Manifest: strings.Replace(bot("  permissions: {internet: Open, egress: [{host: github.com}]}\n"), "{harness: claude-code}", "{harness: claude-code, confined: true}", 1)},
		{Requirement: "INET-1", Name: "a confined Bot that is Listed is admitted", Admit: true,
			Manifest: strings.Replace(bot("  permissions: {internet: Listed, egress: [{host: github.com}]}\n"), "{harness: claude-code}", "{harness: claude-code, confined: true}", 1)},

		{Requirement: "OWN-4", Name: "a malformed ownership marker does not refuse the object", Admit: true,
			Manifest: strings.Replace(bot(""), "{name: mira}", "{name: mira, labels: {bot.garam.sh/managed-by: Example}}", 1)},
	}
}

// scopeTokens is n distinct scope tokens, the items of a YAML flow sequence.
func scopeTokens(n int) string {
	tokens := make([]string, n)
	for i := range tokens {
		tokens[i] = fmt.Sprintf("s%d", i)
	}

	return strings.Join(tokens, ", ")
}

// hostsBeyond64 is 64 more distinct hosts, so a target that names them after one host names 65.
func hostsBeyond64() string {
	var b strings.Builder
	for i := range 64 {
		fmt.Fprintf(&b, "    - {host: h%c%c.example.com}\n", 'a'+i/26, 'a'+i%26)
	}

	return b.String()
}
