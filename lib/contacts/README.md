# lib/contacts

How a person, a bot or a team is found by its name or by the work it
does, and in what order (ADR-0396, garam-server ADR-0394 decision 3):
`contacts.go` holds what is indexed and the order, `text.go` how text is
cut into pieces, `name.go` when a name is hit and which names look
alike. The doc comments in the package are authoritative for each rule.

- **To be imported by** garam-server's `platform/`, by version, for an
  organization's contacts, and by `garam-desktop/` for a person's own
  bots. Neither imports it yet.
- **It decides nothing of permission.** It ranks what it is given, and
  its caller shows only what the asker may see. An entry is found by a
  team of its only where `Query.Teams` names that team, so its caller
  asks about those `TeamsNamed` answers first (garam-server ADR-0409).
- **What it finds is held by a test**: `found_test.go` makes 10,000
  entries and asks for 40 duties and 100 names, and fails when a share
  of them found differs from the one it states. Those are ADR-0394's,
  its errata included. A change to a rule that moves a share
  is a change to that record.
- **Gate:** `make -C lib/contacts ci`.
