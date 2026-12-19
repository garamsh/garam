# ADR 0345: The bots a supervisor held and a supervisor's credential events are deleted, and the credential kinds name no supervisor

> Status: accepted
> Date: 2026-12-19

Drafted for garamsh/garam-server#42, whose decision comment of
2026-12-18 chose its option (a). It supersedes decisions 3 and 4 of
[ADR-0337](./0337-garam-keeps-no-standalone-hosts-supervisor-and-its-approvals-and-routes-go-with-no-alias.md).

## Context

- **Rows that name a supervisor no longer parse.** #3081 withdrew the
  `supervisor` type from `lib/grn`'s catalogue (ADR-0337 decision 5),
  and `grn.Parse` refuses a type the catalogue does not declare.
- **A fenced bot breaks its organization's bot list.** ADR-0337
  decision 3 left a bot a supervisor held in place, its assignment
  still naming the supervisor, for an administrator to delete.
  garam-server parses an assignment's assignee when it reads the
  assignment, so one such bot makes its organization's bot list and
  that bot's read answer an internal error.
- **A supervisor's credential events are stored and unread.**
  ADR-0337 decision 4 kept them readable on `listCredentialEvents`.
  Since #3081 that read refuses a supervisor's GRN as an undeclared
  subject with 400, so the rows stay in `audit_credential_events` and
  nothing reads them.
- **Every such row predates the first release.** The organization's
  rule before release keeps no alias for an old name or path. Keeping
  the stored rows readable would take a list of withdrawn types that
  `lib/grn` still parses, which is that alias.

## Decision

1. **A bot a supervisor held is deleted.** A garam-server platform
   migration deletes every bot whose assignment names a supervisor's
   GRN, with its group and project memberships. Its assignment,
   execution, activations, tokens and events go with it by the
   references that cascade from the bot. The deletion ADR-0337 left to
   an administrator is made once, here. From then on an assignment
   names an operator alone, and the schema refuses any other assignee.
2. **A supervisor's credential events are deleted.** The same
   migration deletes every credential event whose subject is a
   supervisor or whose credential is a supervisor's certificate or
   credential. The stored credential kinds keep
   `operator_certificate`, `bot_access_token` and
   `instance_registration_token`.
3. **The API names no supervisor's credential.**
   `CredentialEvent.credential` drops `supervisor_certificate` and
   `supervisor_credential`, and `listCredentialEvents` names an operator
   and a bot as its subjects. The SDKs are regenerated to match. garam
   keeps no list of withdrawn GRN types.
4. **The migration says what it deleted.** It reports the number of
   bots and of credential events it deleted in a notice. Its down
   migration restores the constraints it tightened and none of the
   rows.

## Consequences

- An organization that held such a bot reads its bot list again. The
  bot is gone rather than fenced, and no stored row a read parses names
  a supervisor.
- The deleted credential events are lost. The evidence of the
  supervisors' machine authentications stays in garam-server's
  `machine_authentication_evidence`, which only its inventory query
  reads and which parses no GRN.
- The rows are deleted when the migration runs, so the number of each
  in a deployed database is counted before it is deployed
  (garam-server#42).

## Signs the decision was wrong

- An audit question about a supervisor's credentials is asked after a
  deployment ran the migration, and the answer needed the deleted
  events.
- A deployment's count before the migration finds a bot a supervisor
  held that its organization still runs work on.
