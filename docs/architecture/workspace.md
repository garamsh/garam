# Workspace registry

**None of this is built.** A workspace is a named environment a bot
runs in; this document describes the direction taken in
[ADR-0180](./adr/0180-garam-adds-a-workspace-registry-and-how-a-workspace-reaches-models-is-open.md)
(proposed). ADR-0180's decisions apply only if that ADR is accepted,
except its decision 3, how a workspace reaches models, which
[ADR-0190](./adr/0190-ai-gateway-is-an-interface-deployable-at-garam-or-in-the-organizations-own-environment-and-a-session-has-one-brain.md)
decides.

## Proposed decisions (ADR-0180)

- **A workspace has three declaration paths:** a file, a Kubernetes
  CRD, or garam's dashboard and API.
- **A Workspace is exclusive or shared-read.**
- **One owner per object**, named by a `managed-by` annotation.
- **The workspace holds no real model keys.** What reaches a
  workspace for model access is a short-lived credential.
- **Two permission kinds.** People's permission (RBAC and garam IAM)
  governs who may create, read, update and delete workspace objects.
  The bot's permission (`spec.permissions`) governs what the bot
  running inside a workspace may do.

## Decided (ADR-0189, bot ADR 0096)

- **A workspace reaches its model at the egress gateway's LLM
  listener** ([ai-gateway.md](./ai-gateway.md)), garamsh/sluice, with
  the placeholder its place's model route binding gives it as its key;
  the gateway puts the route's own key in its place, so the provider
  key never reaches the workspace. garam runs no model gateway, and
  interface 5 is retired (bot ADR 0096).
- **A bot's `spec.permissions` become Cedar policies**, decided by the
  policy service for what reaches garam and by the place's own
  evaluator for the rest, and translated the same way for a bot run
  without garam
  ([ADR-0189](./adr/0189-a-bot-garam-declares-is-an-iam-principal-whose-connector-exchanges-for-its-token-and-one-cedar-policy-decides-what-it-may-do.md)
  decision 4).
- **A Workspace's GRN type is `iam/workspace`**
  ([ADR-0189](./adr/0189-a-bot-garam-declares-is-an-iam-principal-whose-connector-exchanges-for-its-token-and-one-cedar-policy-decides-what-it-may-do.md)
  decision 3).

## Decided ([ADR-0442](./adr/0442-a-clusters-administrator-declares-a-model-provider-and-a-trust-policy-garam-declares-bots-and-workspaces-and-a-cluster-bot-reaches-the-internet-but-never-the-clusters-own-network.md))

- **`WorkspaceClass` and `BotPool` are removed.** A workspace's `cpu`,
  `memory` and `disk` are the Bot's own `resources`, or the
  `Workspace`'s, and one left out is the installation's default. The
  place a workspace runs at is an installation value. Until that is
  built, a workspace is made by its class as before.
- **A changed default never changes a disk that exists**, and no step of
  an upgrade deletes a workspace's files.
- **What a workspace on a cluster reaches** is in
  [clusters.md](./clusters.md).

## Open questions

- **Billing and audit at a gateway in an organization's
  environment.** What it records stays there, and garam reads usage
  from the egress gateway's records
  ([ai-gateway.md](./ai-gateway.md) §Current decisions).
