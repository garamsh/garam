# ADR 0332: garam's connector marks what it applies as the controller binding garam, with the record's GRN as its source

> Status: accepted
> Date: 2026-12-17

Drafted for #2276 and #2277 (board #2343, row 6-1), with bot ADR 0101,
which names a Bot's controller by a binding and has interface 1's
marker carry an opaque source in place of garam's cluster record and
declaration.

## Context

garam's connectors (the operator's connector at a registered cluster,
and `connector/cmd/default`) wrote interface 1's garam marker:
`bot.garam.sh/managed-by: garam` and the cluster record's GRN, the
declaration's identifier and its generation in three annotations
interface 1 named. They read those annotations back to report each
object and to keep one record from touching another's (interface 4's
DECL-11, DECL-14, REP-1). The operator's manager built a garam-owned
Bot's GRN, `grn:<org>/iam/bot/<declaration id>`, from them, as the
address of its mailbox, and the desktop read the organization and the
declaration from them to open the bot at garam.

Bot ADR 0101 removes those annotations from interface 1. What it keeps
is `managed-by`, naming a controller binding, and
`bot.garam.sh/source` with `bot.garam.sh/source-generation`, which the
place never parses.

## Decision

1. **garam's binding is named `garam`.** garam's connectors write
   `bot.garam.sh/managed-by: garam`, and the chart renders garam's
   binding under that name where `connector.garamMachine` is set
   (operator ADR 0113).
2. **The source is the object's record at garam,
   `grn:<org>/iam/<kind, lower case>/<declaration id>`,** `<org>` the
   cluster record's organization. For a Bot that is the bot's GRN, the
   address its mailbox is polled at, so the runtime takes it from the
   marker as it is and the manager builds no GRN.
   `bot.garam.sh/source-generation` is the declaration's generation.
3. **The record is garam's own annotation, `garam.sh/cluster`,** the
   cluster record's GRN, which interface 1 does not name and only
   garam's connectors read. An object is a record's only where its
   `managed-by` is `garam`, its record annotation is a GRN, and its
   source is a record of that GRN's organization.
4. **Interface 4 states it.** DECL-11 of its release 0.8.0 names the
   four keys and their forms. The report's `owner` stays `garam` or
   `cluster`, and an object of another binding is not reported.
5. **The desktop reads the bot from the source.** A Bot of the binding
   `garam` whose source is `grn:<org>/iam/bot/<id>` opens as that
   organization's bot `<id>`.

## Rejected alternatives

- **Keep the three annotations as garam's own, under `garam.sh/`.**
  The source already names the declaration, and a second copy could
  disagree with it.
- **The declaration identifier alone as the source.** It reads only
  beside the record, and the runtime would need garam's GRN form to
  address its mailbox, which bot ADR 0101 keeps out of it.

## Consequences

- No installed cluster carries the old annotations, so nothing is
  migrated.
- `connector/internal/declaration`, the operator's
  `internal/declaration` and the desktop's place watcher each parse the
  source, against the record's organization where they hold one.

## Signs the decision was wrong

- One declaration applies objects of two kinds that need one record.
- garam's mailbox addresses a bot by something other than its GRN.
