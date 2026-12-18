# ADR 0344: A cluster's connector is its egress gateway's token broker, and asks garam for each app connection token by interface 4, not the live channel

> Status: accepted
> Date: 2026-12-19

Drafted for #3120 (the issuing half) and #3121. The issue asked for a
section added to ADR-0342; that record is merged and frozen, so this is
the new record that amends its decision 7. The gateway's side is
sluice ADR 0008 and mvmd ADR 0174 (garamsh/mvmd#1228); the wire is
`bot/api/cluster-connection/v1alpha1/README.md` release 0.15.0,
CTOK-1 to CTOK-6; the connector's side is
`bot/operator/docs/architecture/connector.md`; how garam-server answers
and records the call is garam-server's `clusters.md`.

## Context

- **sluice asks a broker its caller runs** (sluice ADR 0008, mvmd ADR
  0174): on a cluster it calls `sluice.token.v1.TokenBroker/IssueToken`
  of sluice's `tokenapi` module at a `dns:///<host>:<port>` address over
  TLS, sending its ServiceAccount's projected token as `authorization`
  metadata. The request names the connection, the workspace's Sandbox
  by namespace, name and uid, and the `mvmd.garam.sh/principal` the
  Sandbox carries. mvmd binds a broker secret only for a Sandbox that
  carries a principal. This contract is sluice's and does not change
  here.
- **ADR-0342 decision 7 said garam-server answers the call coming from
  a cluster's connector "over its live channel" (ADR-0338).** The live
  channel cannot carry it: the channel's HTTP/2 makes garam the client
  and the connector the server (cluster-connection v1alpha2 CH-2), so
  only garam sends a request on it. A call the connector starts would
  need a second protocol framed inside a stream garam holds open, with
  no conformance suite under v1alpha2 to hold it.
- **The connector already asks garam for a bot's sake outbound.**
  Interface 4 (cluster-connection v1alpha1) is HTTPS the connector opens
  under its record's token (AUTH-1, AUTH-2), and the bot-token mint
  already refuses a bot no live declaration places on the record
  (AUTH-5). Its conformance suites run against garam-server and the
  reference server.

## Decision

1. **The connector is its cluster's token broker.** It serves
   `TokenBroker/IssueToken` over gRPC on interface 6's listener and
   serving certificate, at the connector's Service, and admits a caller
   only where a TokenReview authenticates its projected token for the
   chart's audience as one of the egress gateways' ServiceAccounts the
   chart names; any other is refused `UNAUTHENTICATED`. The chart renders
   the gateway's `--token-broker` value and the audience for mvmd's
   install values.
2. **garam is asked by interface 4, not the live channel.** This amends
   ADR-0342 decision 7: the connector asks by `POST
   /cluster-connection/v1alpha1/connections/token` (release 0.15.0),
   outbound over HTTPS under its record's token, once per gateway
   request, and answers the gateway at once with garam's token or with
   the gRPC code of garam's refusal (403 `PERMISSION_DENIED`, 404
   `NOT_FOUND`, 409 `FAILED_PRECONDITION`, anything else
   `UNAVAILABLE`). The rest of ADR-0342 stands, and sluice's `tokenapi`
   contract between the gateway and the connector is unchanged.
3. **The connector names the Bot; it decides nothing else.** It asks
   only for a Sandbox of the agent-sandbox place its release made, with
   the uid the gateway named, for a garam-owned Bot it applied from a
   declaration it still holds, and sends that Bot's declaration
   identifier, the Sandbox and the principal as the gateway passed it. A
   Sandbox it did not make is refused `PERMISSION_DENIED` without
   asking.
4. **garam decides from its own records, in this order:** the record
   the token authenticates; the Bot the request names, placed on that
   record by a live declaration; the principal equal to that Bot's GRN;
   the connection, of the record's organization; its allow list; its
   status. The principal is compared and acted on for nothing else, so a
   Sandbox annotation that names another bot refuses rather than
   borrows. A refusal of the first three and of the allow list is one
   answer, 403 `connection_not_allowed`.
5. **The principal is the bot's GRN.** The connector writes
   `mvmd.garam.sh/principal`, `grn:<org>/iam/bot/<declaration id>`, on
   each Sandbox it makes for a garam-owned Bot it applied, and none on
   another, so mvmd binds a broker secret for garam's bots alone.
6. **No side keeps a token.** The connector holds one only to answer
   the one gateway request it asked for and logs none; garam records
   each issue and each refusal with the record, the Bot, the Sandbox
   and the connection, and no token.

## Consequences

- The token broker needs one cluster right, `create` on `tokenreviews`,
  rendered only where the chart names gateways.
- mvmd's gateway verifies the connector against the CA file mvmd's
  install gives it; the connector's serving certificate chains to the
  root its trust ConfigMap publishes, so mvmd's install has to pass that
  root as `--token-broker-ca-file`.
- A cluster whose garam-server is older than interface 4 release 0.15.0
  gets 404 for every token, answered `NOT_FOUND`; nothing else changes.
- Each gateway request for a token costs one HTTPS call to garam at
  most every five minutes per workspace and connection, since the
  gateway reuses a token that long.

## Signs the decision was wrong

- The live channel grows calls the connector starts for another reason,
  and a second outbound path for the token is the odd one out.
- The connector's naming of the Bot and garam's check disagree in
  practice, as a Sandbox's labels and its owning Bot drifting apart.
- A gateway outside the agent-sandbox place needs tokens, and the
  connector's lookup by Sandbox does not reach it.

## Options considered

- **Carry the call on the live channel.** garam would hold a standing
  call open on it and the connector write framed requests into its
  answer: a request protocol inside a stream, without a suite to hold
  either side to it.
- **Let garam trust the principal.** It is the annotation of an object
  anyone who can write the Sandbox can change, and the connector's
  credential is what garam can verify.
- **Verify the gateway's token locally against the API server's keys,
  as the usage receiver does.** A TokenReview also refuses a bound token
  whose Pod or ServiceAccount is gone, and #3121 settled it.
