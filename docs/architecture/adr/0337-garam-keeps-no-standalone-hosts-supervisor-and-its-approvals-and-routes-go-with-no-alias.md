# ADR 0337: garam keeps no standalone host's supervisor, and its approvals and routes go with no alias

> Status: accepted; decisions 3 and 4 superseded by [ADR-0345](./0345-the-bots-a-supervisor-held-and-a-supervisors-credential-events-are-deleted-and-the-credential-kinds-name-no-supervisor.md)
> Date: 2026-12-17

Drafted for #3062. It supersedes
[ADR-0082](./0082-a-standalone-host-runs-its-agent-under-a-supervisor-an-administrator-approves-by-its-keys.md),
[ADR-0111](./0111-a-directly-attached-runtime-is-activated-by-a-one-agent-host-authority-on-the-generation-it-reports-and-its-store-lock.md)
and
[ADR-0164](./0164-the-policy-service-decides-a-supervisors-activation-of-the-agent-it-holds.md)
in full, and in part
[ADR-0100](./0100-every-machine-caller-authenticates-with-a-garam-issued-credential-and-short-lived-tokens-over-server-tls.md)
(the supervisor's credential, its exchange and `machine-token.v1`'s
`garam_st_` tokens) and
[ADR-0328](./0328-garam-ships-no-standalone-host-and-a-pc-hosts-a-bot-only-through-a-members-enrollment.md)
(what decision 2 kept of the organization's lists, withdrawal and
revocation).

## Context

- **Nothing enrolls a host any more.**
  [ADR-0335](./0335-an-organization-asks-no-member-for-a-bot-and-an-owner-applies-to-register-their-own.md)
  removed `approveBotEnrollment` and the machine API's standalone
  enrollment, so no approval is made and none is spent. What ADR-0328
  kept for the approvals and supervisors already made stayed:
  `listBotEnrollments`, `withdrawBotEnrollment`, `listBotSupervisors`,
  `revokeBotSupervisor`, the machine API's `exchangeToken` under the
  `standalone` tag, the supervisor's credential and its tokens.
- **No caller is left.** garam ships no host runner (ADR-0328), the
  desktop hosts no organization's bot (ADR-0335 decision 4), and the
  console's places page is the only reader of the two lists. ADR-0328
  decision 5 makes removing a kept route its own decision.
- **A kept supervisor outlives its reason.** Since garam-server#32
  removed the member-hosted approvals, a supervisor a member's
  acceptance registered no longer ends when that member leaves the
  organization: the clean-up and `bot_request_id` went together. A
  path no one can enter again keeps that gap open until an
  administrator revokes each one by hand.

## Decision

1. **The routes and contracts go, with no alias.** From
   `api/openapi.yaml`: `listBotEnrollments`, `withdrawBotEnrollment`,
   `listBotSupervisors`, `revokeBotSupervisor` and the schemas only they
   answered (`BotEnrollmentPage`, `BotEnrollmentListing`,
   `BotEnrollmentReplacement`, `BotEnrollment`, `BotSupervisorPage`,
   `BotSupervisor`). From `api/machine.yaml`: `exchangeToken`, the
   `standalone` tag, the `machineCredential` scheme and `MachineToken`.
   `mintBotAccessToken`, `activateBot`, `deactivateBot` and
   `introspectBotExecution` answer an operator alone. The SDKs, the CLI
   and the refusal sentences are regenerated or trimmed to match.
2. **garam keeps no standalone host's supervisor.** garam-server
   removes their handlers, the standalone approval and supervisor
   services and stores, the supervisor's credential and its
   `garam_st_` tokens, the router's confinement of a supervisor's
   token and the platform's feed of `Iam::Supervisor`, and a new
   migration drops `bot_enrollments`, `bot_supervisors`,
   `supervisor_credentials` and `supervisor_tokens`. Every supervisor,
   the ones a member's acceptance registered included, ends with them,
   which closes the gap garam-server#32 left.
3. **A bot a supervisor held is left fenced.** Its assignment still
   names the supervisor's GRN, which nothing can authenticate as, so
   it activates no generation; an administrator deletes it as any bot.
   The migration counts such bots in its header and touches none.
4. **The audit record stays.** Credential events already recorded for
   a supervisor stay readable on `listCredentialEvents`, whose kinds
   keep `supervisor_credential` for them; nothing records a new one.
5. **The policy manifests follow on their own.** `Iam::Supervisor`,
   `supervisor-bot-activate` and `iam:bot.enroll` are garam-server's
   manifests and garam's generated catalogue, which land in that order
   (garam-server ADR-0333); #3081 removes them. Until it lands, the
   platform feeds no supervisor and no route checks `iam:bot.enroll`,
   so both are inert.

## Consequences

- A bot runs only where an operator holds it, a cluster the
  organization registered, or on its owner's PC as a registered
  personal bot (ADR-0335). No machine caller presents a
  credential garam answered once; an operator authenticates by its key.
- Direct placement has no authority left to admit it;
  `agent-enrollment.v1` already refused it.
- The removed code stays in git history, and garam-server's old
  migrations still create the tables before the new one drops them.

## Signs the decision was wrong

- A deployment turns out to hold an active supervisor whose bot it
  still needs, and the fenced bot cannot be moved to an operator by a
  managed replacement (ADR-0107).
- A caller outside garam is found presenting a `garam_st_` token or a
  supervisor's credential.
