# cluster-connection v1alpha1 conformance

The tests an implementation of `README.md` must pass, each named and mapped to the requirements it holds. Every requirement there appears here, except parts that no black-box test observes on its own. T-1's server half is one. T-3, the path prefix, is another, and every test exercises it. REP-10 and REP-11 are a third, in part: the fixture names no clock and no availability answer, so the suite holds only the range of `connector.contactInterval` and that the server keeps it, and the availability a server derives is that server's own test. REP-12 is a fourth, in part: the suite holds the member's form and that a server keeps it, and what a server writes for the release it read is that server's own test. The client half is held where the client can read the definitions, which the client suite's `system:masters` always can; a client leaving the member out where it cannot read them is that client's own test. DECL-17 and REP-13 are a fifth, in part: the server suite holds that an answer carries the organization's policy and that a server keeps and refuses the report's members, and what a server shows of them is that server's own test. Their client half needs the `TrustPolicy` definition on the API server and the client's access given on its command line, which the client suite holds neither of, so a client's writing the policy where its access is `write`, and only there, is that client's own test. REP-14 is a sixth, in part: the server suite holds that an event is kept once by its source and id, that a malformed item is refused and that a foreign declaration's event is ignored, through the fixture's sums. Its client half needs an egress gateway that sends the client events and a sender the client admits, which the client suite runs neither of, so a client's carrying an event until a report carrying it is accepted, and not after, is that client's own test. REP-15 is a seventh, in part: the server suite holds that a server keeps the routes as sent, that a later report's routes replace them and that a malformed item is refused, and which routes a server offers a Bot is that server's own test. Its client half needs the `ModelProvider` definition on the API server, which the client suite does not install, so a client's sending every route of its cluster, and leaving the member out where it could not list them, is that client's own test. CTOK-1 to CTOK-6 are an eighth, in part: the server suite holds what a server answers each request, through the fixture's `connection`, and that a token reaches no refusal's body. The record a server keeps of each issue and refusal, its renewal with the provider and its 503 when the provider cannot be reached are that server's own tests (CTOK-4, CTOK-5). Their client half needs an egress gateway that asks the client for a token and a Sandbox the client made, which the client suite runs neither of, so a client's asking only for its own workspaces, its answers to the gateway by the server's status and its keeping no token are that client's own tests (CTOK-2, CTOK-5, CTOK-6). CTOK-7 and CTOK-8 are held in the server suite through the fixture's `connection`, which carries what a server answers a bound token with; that a server binds the token to the key by `cnf.jkt`, and writes the comment, are that server's own tests, and the client half is the client's own (the gateway's key and its answer need an egress gateway). DECL-19 is held in the server suite by the GRN each apply change carries and the fixture names; that a client uses it as the Bot's GRN is the client's own test, since the client suite sees no GRN a Bot is named by. REG-9 and WID-1 to WID-5 are a ninth, in part: the server suite holds that a server keeps the identity a registration or a signed request sends, refuses an unproved or malformed one and answers it as held, through the fixture's `workload-identity`. WID-4 and WID-5 are that server's own tests, since the bot-token exchange is garam's and not this protocol's route. Their client half is the client's own test until a client sends an identity: the client suite's reference server records none. REP-17 is a tenth, in part: the suite holds that a server keeps the member, and what a server writes by it, and that a client sends it where it serves every Bot, are their own tests. REP-18 is an eleventh, in part: the server suite holds that a server keeps the engines as sent, that a later report without them drops them and that a malformed item is refused, and what a server writes or shows by them is that server's own test. Which engines a client lists depends on what its place runs, which the client suite cannot set up, so a client's listing only those it would make a place for is that client's own test. VER-1 is the package's, held by review.

## Suites

There are two suites. Each reaches an implementation only through the protocol and the fixture named below, never through its internals.

| Suite | Runs against | Fixture the implementation supplies |
|---|---|---|
| Server | A server's base URL and its trust root | A command the suite runs with one subcommand per action. Each prints JSON: `mint-token`, `declare <file>`, `tombstone <id>`, `latest-report`, `revoke-keys`, `revoke-key`, `delete-cluster`, `expire-cursors`, `trust-policy`, `usage`, `connection`, `workload-identity`. garam implements it over its own API. The reference server implements it in memory. |
| Client | The client under test, started by the suite against the reference server and a Kubernetes API server carrying interface 1's CRDs | A command line the suite fills in, as §The client command line says |

### The server fixture

Each subcommand exits 0 and prints its answer as one JSON object, or, when the server refuses it, exits non-zero and prints T-5's error body.

| Subcommand | Does | Prints |
|---|---|---|
| `mint-token [--cluster <grn>] [--expired]` | Mints a registration token for the record named, or for a new record. `--expired` mints one already past REG-5's hour. | `registrationToken`, `cluster` |
| `declare <file>` | Places the declaration the file holds, `{"cluster", "id", "resource", "traceparent", "object"}`, as a new one or, where `id` names one, as its next generation. It refuses an object breaking DECL-7, DECL-8 or DECL-9, and a `traceparent` that is no W3C traceparent. `id`, `resource` and `traceparent` are optional; `traceparent` stands for the request that wrote the declaration (DECL-18), and `resource` for the identifier a server draws for a resource whose `id` is an alias, which a server that draws its own ignores (DECL-19). | `id`, `generation`, `grn`, the GRN the server named the resource by |
| `tombstone <id>` | Deletes the declaration by a tombstone. | `id`, `generation` |
| `latest-report <grn>` | Reads the record's kept report and its `lastContactAt`, each `null` when there is none. | `cluster`, `lastContactAt`, `report` |
| `revoke-keys <grn>` | Withdraws every key of the record. | `cluster` |
| `revoke-key <grn> <kid>` | Withdraws the one live key of the record whose thumbprint is `kid`. The record still counts it as held (ROT-4). | `cluster` |
| `delete-cluster <grn>` | Deletes the record. | `cluster` |
| `expire-cursors <grn>` | Purges every tombstone of the record, and every cursor answered so far. | `cluster` |
| `usage <grn>` | Reads what the usage events the server kept for the record (REP-14) sum to: one line for each Bot, route and model, with the events' `requests`, `inputTokens`, `outputTokens` and `refused` summed, and `limits` the number of limit events. | `cluster`, `usage` (each `declarationId`, `route`, `model`, `requests`, `inputTokens`, `outputTokens`, `refused`, `limits`) |
| `connection <grn> <file>` | Has the record's organization keep the app connection the file holds, replacing one of the same name: `{"name", "status", "accessToken", "expiresAt", "hosts", "header": {"name", "scheme"}, "allowAll", "allowed"}`, `status` `connected` or `reconnect_needed`, `allowed` the declaration identifiers of the bots it allows, and `allowAll` true where it allows every bot of the organization, and optionally `tokenType` and `userAgentComment`. The server answers the access token as the file holds it, as one it renewed (CTOK-4), and `tokenType` and `userAgentComment` with it where the request carries `proofJwk`, and neither where it carries none (CTOK-7, CTOK-8). | `cluster`, `connection` |
| `workload-identity <grn>` | Reads the workload identity the record holds (REG-9, WID-3), `null` where it holds none. | `cluster`, `workloadIdentity` |
| `trust-policy <grn> <file>` | Has the record's organization keep the TrustPolicy spec the file holds as its trusted signers (DECL-17), or none where the file holds `null`. | `cluster`, `trustPolicy` |
| `place <grn> <organization> <cluster>` | Has the server call the record's organization and the record by these names (DECL-20), or by none where both are empty. | `cluster`, `place` |

### The client command line

`CONFORMANCE_CLIENT` is the client's command line, split on white space. The suite fills in each placeholder below where an argument names it.

| Placeholder | Filled with |
|---|---|
| `{base-url}` | The base URL of a reference server the suite runs for the one test (T-3) |
| `{trust-file}` | A PEM file holding the root that server's certificate chains to (T-2) |
| `{token-file}` | A file holding a registration token minted for a new record (REG-1) |
| `{release-namespace}`, `{release-name}` | The release the client is, which a claim names as `<release-namespace>/<release-name>` (CLAIM-1) |
| `{watch-namespaces}` | The watched namespaces, comma-separated |
| `{rotation-period}` | Optional. How long a key signs before the client rotates it, a Go duration. Tests that rotate fill it with seconds; an argument naming it is left out of every other test |
| `{report-only}` | Optional. `true` where the client reports only (DECL-15), and `false` otherwise |
| `{listen-address}` | Optional. A free loopback address, `127.0.0.1:<port>`, unique to this instance, for every listener the client opens in-cluster for other interfaces. Tests run in parallel, so a client that listens takes its address from here, and not from a fixed port |

A test whose placeholder the command line does not name is reported pending, by name. The client reaches the API server through the kubeconfig `KUBECONFIG` names, with the rights of `system:masters`. `CONFORMANCE_CLIENT_SECRETS` names the empty Secrets the client's installer creates in its release namespace before it starts, comma-separated. `CONFORMANCE_CLIENT_CONFIGMAPS` names the empty ConfigMaps it creates there, the same way.

## Running the suites

The suites are built under `conformance/` beside this file, as Go tests behind the build tag `conformance`. Each runs every test below under its name, and reports a test it cannot reach as pending, by name, after its results, never as passed.

- **Server suite:** `CONFORMANCE_BASE_URL`, `CONFORMANCE_TRUST_FILE` and `CONFORMANCE_FIXTURE` (the fixture command, split on white space) name the server under test. `go test -tags=conformance ./conformance/server/` runs it. `make -C operator conformance-server`, from the repository root, runs it against the reference server.
- **Client suite:** `KUBEBUILDER_ASSETS` names envtest's binaries. `go test -tags=conformance ./conformance/client/` runs it, its tests in parallel. `make -C operator conformance-client`, from the repository root, runs it against `operator/cmd/connector`.

## Server suite

| Test | Holds |
|---|---|
| `server/registration/accepts-fresh-token` | REG-1, REG-6 |
| `server/registration/refuses-spent-token` | REG-3, REG-4 |
| `server/registration/refuses-unknown-token-same-as-spent` | REG-4 |
| `server/registration/refuses-expired-token` | REG-4, REG-5 |
| `server/registration/spends-token-on-refused-key` | REG-3 |
| `server/registration/refuses-private-jwk-members` | REG-2 |
| `server/registration/withdraws-earlier-keys` | REG-6 |
| `server/registration/distinct-tokens-are-unpredictable` | REG-8 |
| `server/registration/throttle-spends-nothing` | REG-8 |
| `server/auth/refuses-missing-token` | AUTH-1, AUTH-2 |
| `server/auth/refuses-after-cluster-deleted` | AUTH-2 |
| `server/auth/refuses-after-key-revoked` | AUTH-2 |
| `server/auth/token-reaches-no-other-operation` | AUTH-4 |
| `server/auth/mint-only-bots-placed-on-record` | AUTH-5 |
| `server/registration/keeps-workload-identity` | REG-9 |
| `server/registration/refuses-malformed-workload-identity` | REG-3, REG-9, WID-1 |
| `server/rotation/accepts-proved-successor` | ROT-1, ROT-3 |
| `server/rotation/refuses-bad-proof` | ROT-2 |
| `server/rotation/refuses-replayed-proof` | ROT-2 |
| `server/rotation/refuses-rotation-without-current-key-signature` | ROT-2 |
| `server/rotation/refuses-authorization-for-another-successor` | ROT-2 |
| `server/rotation/refuses-authorization-by-retired-key` | ROT-2 |
| `server/rotation/repeat-answers-first-success` | ROT-4 |
| `server/rotation/refuses-third-key` | ROT-4 |
| `server/rotation/refuses-key-held-before` | ROT-4 |
| `server/rotation/predecessor-live-24h` | ROT-3 |
| `server/rotation/keeps-earlier-deadline` | ROT-3 |
| `server/workload-identity/replaces-signed-identity` | WID-2, WID-3 |
| `server/workload-identity/accepts-eight-large-keys` | WID-1, WID-2 |
| `server/workload-identity/refuses-unproved-identity` | WID-2 |
| `server/workload-identity/refuses-identity-by-retired-key` | WID-2, REG-6 |
| `server/workload-identity/refuses-replayed-identity` | WID-2 |
| `server/workload-identity/refuses-malformed-identity` | WID-1, WID-2 |
| `server/declarations/full-set-without-cursor` | DECL-1, DECL-5 |
| `server/declarations/changes-in-write-order` | DECL-2 |
| `server/declarations/answers-at-once-when-pending` | DECL-3 |
| `server/declarations/wakes-held-poll-on-write` | DECL-3 |
| `server/declarations/empty-answer-keeps-cursor` | DECL-4 |
| `server/declarations/carries-organizations-trust-policy` | DECL-17 |
| `server/declarations/carries-writing-requests-traceparent` | DECL-18 |
| `server/declarations/carries-resource-grn` | DECL-19 |
| `server/declarations/carries-place-names` | DECL-20 |
| `server/declarations/tombstone-carries-id` | DECL-2 |
| `server/declarations/expired-cursor-is-410` | DECL-6 |
| `server/declarations/expired-cursor-is-410-with-no-tombstone-left` | DECL-6 |
| `server/declarations/refuses-undeclared-kind` | DECL-7 |
| `server/declarations/refuses-secret-value` | DECL-8 |
| `server/declarations/refuses-image` | DECL-9 |
| `server/reports/accepts-report` | REP-1, REP-5 |
| `server/reports/keeps-last-received` | REP-5 |
| `server/reports/accepts-degraded-report` | REP-6 |
| `server/reports/records-last-contact` | REP-5 |
| `server/reports/resends-tombstone-for-orphan` | DECL-16 |
| `server/reports/resends-no-tombstone-for-orphan-never-deleted` | DECL-16 |
| `server/reports/keeps-contact-interval` | REP-11 (the member's range) |
| `server/reports/refuses-contact-interval-out-of-range` | REP-11 (the member's range) |
| `server/reports/keeps-hub` | REP-17 |
| `server/reports/keeps-definitions-release` | REP-12 |
| `server/reports/refuses-malformed-definitions-release` | REP-12 |
| `server/reports/accepts-report-without-definitions` | REP-12 |
| `server/reports/keeps-trust-policy-access` | REP-13 |
| `server/reports/refuses-unknown-trust-policy-access` | REP-13 |
| `server/reports/keeps-usage-event-once` | REP-14 |
| `server/reports/refuses-malformed-usage` | REP-14 |
| `server/reports/ignores-usage-of-foreign-declaration` | REP-14, REP-8 |
| `server/reports/keeps-routes` | REP-15, REP-1 |
| `server/reports/refuses-malformed-routes` | REP-15 |
| `server/reports/keeps-capabilities` | REP-16, REP-1 |
| `server/reports/refuses-malformed-capabilities` | REP-16 |
| `server/reports/keeps-engines` | REP-18, REP-1 |
| `server/reports/refuses-malformed-engines` | REP-18 |
| `server/reports/refuses-secret-kind` | REP-7 |
| `server/reports/refuses-undeclared-kind` | REP-7 |
| `server/reports/accepts-refused-outcome` | DECL-12 |
| `server/reports/ignores-foreign-declaration-id` | REP-8 |
| `server/reports/spec-is-never-a-declaration` | REP-9 |
| `server/connection-tokens/issues-for-allowed-bot` | CTOK-3, CTOK-4 |
| `server/connection-tokens/refuses-bot-not-allowed` | CTOK-3 |
| `server/connection-tokens/refuses-bot-not-placed-on-record` | CTOK-3 |
| `server/connection-tokens/refuses-principal-of-another-bot` | CTOK-3 |
| `server/connection-tokens/unknown-connection-is-404` | CTOK-3 |
| `server/connection-tokens/reconnect-needed-is-409` | CTOK-3 |
| `server/connection-tokens/refuses-malformed-request` | CTOK-1 |
| `server/connection-tokens/binds-token-to-proof-key` | CTOK-7, CTOK-8 |
| `server/connection-tokens/refuses-malformed-proof-key` | CTOK-1 |
| `server/transport/ignores-unknown-members` | T-4 |
| `server/transport/error-body-shape` | T-5 |

## Client suite

| Test | Holds |
|---|---|
| `client/registration/generates-key-sends-public-half` | REG-1, REG-2 |
| `client/registration/no-retry-after-refusal` | REG-7 |
| `client/registration/no-retry-after-no-answer` | REG-7 |
| `client/transport/verifies-configured-root` | T-2 |
| `client/transport/ignores-unknown-members` | T-4 |
| `client/transport/backs-off` | T-6 |
| `client/transport/honours-retry-after` | T-6 |
| `client/transport/unknown-error-code-by-status` | T-5 |
| `client/registration/retries-after-429` | REG-7 |
| `client/auth/re-exchanges-once-on-401` | AUTH-1, AUTH-3 |
| `client/rotation/signs-authorization-with-current-key` | ROT-1 |
| `client/rotation/stores-successor-before-sending` | ROT-5 |
| `client/rotation/signs-with-successor-after-answer` | ROT-5 |
| `client/rotation/tries-successor-after-lost-answer` | ROT-5 |
| `client/rotation/tries-successor-after-409` | ROT-5 |
| `client/declarations/applies-full-set` | DECL-1, DECL-11 |
| `client/declarations/waits-for-more-false` | DECL-5 |
| `client/declarations/rereads-on-410` | DECL-6 |
| `client/declarations/ignores-lower-generation` | DECL-10 |
| `client/declarations/marks-own-record` | DECL-11 |
| `client/declarations/refuses-name-held-by-cluster` | DECL-11 |
| `client/declarations/refuses-name-held-by-another-record` | DECL-11, DECL-14 |
| `client/declarations/refuses-invalid` | DECL-12 |
| `client/declarations/reports-unwatched-namespace` | DECL-12 |
| `client/declarations/deletes-only-on-tombstone` | DECL-13 |
| `client/declarations/reports-orphan` | DECL-13 |
| `client/declarations/deletes-orphan-on-tombstone-again` | DECL-13, DECL-16 |
| `client/declarations/leaves-cluster-owned-alone` | DECL-14 |
| `client/declarations/report-only-applies-nothing` | DECL-15 |
| `client/claims/acts-only-under-own-claim` | CLAIM-1, CLAIM-2 |
| `client/claims/never-writes-a-claim` | CLAIM-2 |
| `client/claims/stays-out-of-namespace-claimed-elsewhere` | CLAIM-2 |
| `client/claims/stays-out-of-unclaimed-namespace` | CLAIM-2 |
| `client/rotation/repeat-after-lost-answer-uses-fresh-jti` | ROT-4, ROT-5 |
| `client/rotation/keeps-predecessor-after-409-and-failed-exchange` | ROT-5 |
| `client/reports/whole-view` | REP-1, REP-2 |
| `client/reports/leaves-out-other-records-objects` | REP-1, CLAIM-3 |
| `client/reports/no-secret-or-configmap` | REP-3 |
| `client/reports/within-10s-of-change` | REP-4 |
| `client/reports/at-least-every-5m` | REP-4 |
| `client/reports/goes-on-after-413` | REP-6 |
| `client/reports/backs-off-on-5xx` | T-6, REP-4 |
| `client/reports/waits-retry-after` | T-6, REP-4 |
| `client/reports/waits-retry-after-up-to-60s` | T-6 |
| `client/reports/sends-degraded-form-over-4mib` | REP-6 |
| `client/reports/after-restart` | REP-1 |
| `client/reports/carries-definitions-release` | REP-12 |
| `client/transport/never-listens` | T-1 |
| VER-1 | `SpecRelease` in this package, read by review |

`client/transport/never-listens` checks that nothing listens for this protocol and that the connection to garam is outbound only. The suite runs the client as a process and reads its own sockets from `/proc` (Linux alone). It requires every listening socket to be the one at `{listen-address}`, and none where the command line does not name it. It requires that listener to answer no route of this protocol, the client to hold a connection to the server that it opened, and no connection of the client's to be one a listener accepted. It does not look for the absence of every listener: those of other interfaces are not this protocol's concern. Elsewhere the test is pending.
