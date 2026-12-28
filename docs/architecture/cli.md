# CLI

What the one client CLI, the `garam` binary `garam-cli/` builds, is
responsible for: how a person signs one in, how a bot runs it, what
it keeps between runs, what it calls, and what it does not decide. The
server binaries' commands are [overview.md](./overview.md)'s module
list, and garam-server's `deployment-contract.md`'s.

## Contents
- What it is
- The commands it derives
- Signing in
- Running as a bot
- What it keeps
- What it calls
- What it does not decide
- Not established
- Decisions this rests on

## What it is

`garam-cli/internal/cli` implements it, and
`garam-cli/cmd/garam` builds it into a client binary apart from the
server's garam-server's `platform/cmd/garam`
([ADR-0120](./adr/0120-a-person-signs-the-cli-in-by-the-device-grant-and-holds-a-server-side-session-as-a-bearer.md),
[ADR-0132](./adr/0132-a-root-folder-is-an-executable-unit-named-service-surface-and-code-libraries-sit-under-lib.md)).
Both binaries are named `garam`; the client carries no server command
and the server no user command. It is the one client of every service
on the platform: a service's client commands are its too, and a
service's binary carries none
([ADR-0133](./adr/0133-garam-is-the-one-client-cli-and-carries-every-services-commands-from-garam-cli.md)).
It imports no service's `internal/`. The user commands sit at the top
level:

| Command | What it does |
|---|---|
| `garam login [--no-browser]` | signs the CLI in by the device grant |
| `garam logout` | revokes the CLI's session and forgets its tokens |
| `garam whoami` | names the user the session is for |
| `garam orgs use <org>` | saves the organization later commands act in |
| `garam orgs ...`, `groups ...`, `projects ...`, `members list`, `invitations ...` | organizations, their teams (the API's groups), projects, members and invitations, derived (§The commands it derives) |
| `garam operators ...` | the organization's operators, their keys, delegation and control endpoint, derived (§The commands it derives) |
| `garam bots list`, `garam bots get <bot>` | the organization's bots, with each one's name |
| `garam bots rename <bot> <name>`, `--clear` | names a bot, or clears its name ([ADR-0119](./adr/0119-a-managed-agent-carries-a-display-name-on-its-own-record-set-at-creation-and-renamed-on-agent-rename.md)) |

Every one of them takes `--endpoint`, `--org` and `--output`
(`-o table`, the default, or `-o json`, which writes the API's own
objects).

## The commands it derives

Every browser API operation becomes a command derived from
`api/openapi.yaml` ([ADR-0122](./adr/0122-the-cli-derives-a-command-for-every-browser-api-operation-and-writes-a-secret-to-a-file-alone.md)).

`garam-cli/internal/cli/cligen` writes
`garam-cli/internal/cli/commands.gen.go` from the platform's
specification and `garam-cli/internal/cli/commands.yaml`, which `make -C
garam-cli gen` runs and `make -C garam-cli check-gen` holds current.

- **Grammar.** `garam <noun>... <verb> [arguments]`:
  - the nouns are the path's static segments;
  - the verb is the operationId's first word;
  - the path parameters are the arguments, and an argument beginning
    with `-` follows `--`;
  - a path that ends in its own verb names it once
    (`invitations accept <token>`);
  - query parameters and body properties are kebab-case flags, an object
    one as JSON or `@file`, and `--body` sends the whole body, except
    where a body property is itself named `body`: the flag is that
    property's. The word `null` in the flag of a property that may be
    null sends null;
  - `commands.yaml` renames the few whose derived name reads badly.
- **Sessions.** An operation the specification lets a caller reach
  with none (`security: []`, as `getInvitation` is) sends no session,
  so it runs signed out.
- **Output.** `-o json` is the API's own answer. A table shows the
  answer's scalar properties in declared order, and an answer with none
  prints as JSON. Where it has one array of objects, those are the rows,
  unless `commands.yaml` names another or says that the answer is one
  row.
  An organization that an answer of every organization could not read is
  named on stderr, since the table has no row for it.
- **Unknown words.** A word a noun does not hold, or a stray argument
  after it, is a usage error naming the word: exit 2, and no request is
  sent. It holds for every noun, derived or hand-written, and for the
  top level. A noun given no word prints its help and exits 0, since
  that asks what the noun holds and refuses nothing.
- **Exit codes.** 0 success, 2 usage, 3 not signed in, 4 permission
  denied, 5 not found, 6 conflict, 7 invalid argument, 8 unavailable,
  and 1 for anything else. The server binary ends with 1 on any
  failure.
- **Secrets.** An answer `commands.yaml` lists a secret field of
  (`issueOperatorKey`, `createInvitation`, `mintOperationAuthority`) is
  written whole to the file `--out` names. The file is created at mode
  0600, never over an existing one, before the request is sent, and
  removed if garam refuses or cannot be reached. The command prints the
  answer without the secret and names the file on stderr; without
  `--out`, or with a file already there, it sends nothing.
- **Coverage.** Each of the platform's 500 operations
  is derived, served by a hand-written command, excluded with its
  reason, or pending, and in exactly one of those. `cligen` refuses
  anything else, and so does
  `TestAPIOperations_PlaceEveryOperationOfTheSpecification`.

## Signing in

`garam login` requests a device code, prints the user code and the page
it is approved on, opens that page unless `--no-browser` is passed, and
polls until the code is decided or lapses. It honours `slow_down` and
the interval the answer carries, and keeps polling through a failed
request until the code's expiry, as RFC 8628 §3.5 has a client do. The
page is answered as the path `/device` and joined to the endpoint the
command talks to; the console serves it
(garam-server's `web-app.md` §What it serves). What the server does
with each request is garam-server's `sign-in.md` §The CLI's session.

A command presents the access token as a bearer. Where it lapses within
a minute, the command spends the refresh token for a new pair first,
and a refused refresh answers "not signed in; run garam login".
`garam logout` revokes the session on the server and drops the tokens
from the file. A session already revoked elsewhere is treated as signed
out.

## Running as a bot

**Unbuilt.**
[ADR-0123](./adr/0123-an-agent-calls-the-browser-api-and-the-cli-as-itself-authorized-by-its-own-policies.md)
lets a bot run the CLI as itself, with no sign-in and no browser
step. Today every command presents a person's session. When it is
built it is read where the session's bearer is answered,
`lib/session`, so every command takes it (ADR-0133).

- **A service that rests on garam reads the same token.** codehub's
  `ch` reads the garam session, or the file `GARAM_TOKEN_FILE` names,
  and exchanges it at the issuer for a `codehub` token
  ([ADR-0141](./adr/0141-garam-is-an-oidc-issuer-that-exchanges-sessions-for-audience-bound-tokens-and-services-call-the-policy-service-directly.md));
  `garam` gains a noun for a person who uses garam and a
  service on it. Unbuilt.
- **`GARAM_TOKEN_FILE`** names a file holding the bot's browser
  token ([machine-identity.md](./machine-identity.md) §Browser tokens).
  Where it is set, every command reads that file, presents the token
  as a bearer and sends nothing from the credentials file.
- **Read per command, never written.** The CLI refreshes nothing; the
  bot's assignee replaces the file atomically before the token
  lapses. A file anyone but its owner can read is refused, as the
  credentials file is.
- **No session commands.** `garam login` and `garam logout` refuse
  while it is set, and a refused token exits 3, not signed in.
- **The API still decides.** The organization comes from `--org` as
  for anyone. garam refuses any but the bot's own, as it refuses the
  operations ADR-0123 keeps from a bot whatever its policies say.
- **The bot's own policies are no longer enough for a change**
  ([ADR-0476](./adr/0476-the-web-keeps-the-console-alone-of-its-screens-for-work-and-an-organization-is-managed-there-alone.md)
  decision 8), nor for a read, of what manages an organization. A read
  takes a token that names it, which the app asks for and no command
  line holds, and a change the press of the person who asked
  ([ADR-0478](./adr/0478-a-bot-reads-its-organizations-people-roles-and-teams-only-in-a-turn-its-owner-typed-at-that-pc-and-a-change-takes-the-owners-press.md)).

## What it keeps

`lib/session` holds all of it: the file's format, its lock, the device
grant and the refresh, and the bearer every command presents
(ADR-0133). The desktop app links the same library for its own file
(ADR-0202) and signs in through it by the authorization code instead
(ADR-0340); the CLI names itself to the device grant.

- **The file.** `$XDG_CONFIG_HOME/garam/credentials`, or
  `~/.config/garam/credentials` where that is unset or relative. It
  holds, per endpoint, the session's tokens and their expiries, and the
  organization `garam orgs use` saved.
- **Its permissions.** It is written `0600` in a `0700` directory,
  replaced whole through a file created beside it, and refused when
  anyone but its owner can read it.
- **Concurrent commands.** A read-modify-write holds an exclusive lock
  on `credentials.lock` beside it, so two commands refreshing at once
  spend the refresh token once and the second reads the pair the first
  wrote.
- **Printing.** No command prints a token.
- **Logout keeps the org.** `garam logout` keeps the saved organization.

## What it calls

- **The browser API.** The CLI calls the browser API through
  `lib/platform-sdk-go`, the client and types oapi-codegen generates
  from `api/openapi.yaml`, for every operation
  (`make -C lib/platform-sdk-go gen`; `check-gen` holds it current).
- **The endpoint.** It comes from `--endpoint`, else `GARAM_ENDPOINT`,
  else `https://garam.sh`, and is an origin. It is `https`, or `http` to
  a loopback address alone, because a session's tokens cross it. The
  API is reached under it at `/api`, behind the console's rewrite
  (garam-server's `web-app.md` §How it reaches garam).
- **The organization.** It comes from `--org`, else the saved one, and a
  command that needs one refuses rather than guessing. `garam orgs use`
  reads the organization before saving it, so what is saved is one the
  session reaches.

## What it does not decide

Authorization is the API's: a command sends what the person asked for
and reports what the API answered. A refusal reaches the person as the
API's message under its kind.

## Not established

- **Most resource groups.** The operators and orgs groups are derived.
  Every other operation `commands.yaml` lists under `pending` has no
  command yet, and is enabled a resource group at a time (#1632), until
  the list is empty.
- **Other platforms.** The file lock is `flock(2)`, which builds where
  `syscall.Flock` does. No release publishes the binary for a platform
  without it.

## Decisions this rests on

- [ADR-0136](./adr/0136-a-pending-invitation-is-listed-by-an-id-that-admits-no-one-and-revoking-deletes-it.md)
  — `invitations list` names each pending invitation by an id, and
  `invitations revoke <id>` takes that id and never a token
- [ADR-0003](./adr/0003-single-cli-topology.md) — one binary carries
  every server command; the client's is its own (ADR-0132)
- [ADR-0005](./adr/0005-server-side-sessions.md) — a session is a row
  revoked by deleting it
- [ADR-0120](./adr/0120-a-person-signs-the-cli-in-by-the-device-grant-and-holds-a-server-side-session-as-a-bearer.md)
  — the CLI signs in by the device grant, holds a session as a bearer,
  and keeps it in one owner-only file
- [ADR-0122](./adr/0122-the-cli-derives-a-command-for-every-browser-api-operation-and-writes-a-secret-to-a-file-alone.md)
  — every browser API operation is a command derived from the
  specification, and a secret is written to a file alone
- [ADR-0123](./adr/0123-an-agent-calls-the-browser-api-and-the-cli-as-itself-authorized-by-its-own-policies.md)
  — a bot runs the CLI from a token file its assignee keeps
  current; unbuilt
- [ADR-0132](./adr/0132-a-root-folder-is-an-executable-unit-named-service-surface-and-code-libraries-sit-under-lib.md)
  — the user commands are a client binary of their own, calling the
  platform through a generated SDK
- [ADR-0133](./adr/0133-garam-is-the-one-client-cli-and-carries-every-services-commands-from-garam-cli.md)
  — `garam`, built from `garam-cli/`, is the one client of every
  service, with one package for the session
- [ADR-0141](./adr/0141-garam-is-an-oidc-issuer-that-exchanges-sessions-for-audience-bound-tokens-and-services-call-the-policy-service-directly.md)
  — the session the CLI holds is exchanged at garam's issuer for a
  token bound to one service; unbuilt
