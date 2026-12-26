# lib/skilltext

The rules of a skill's text, which the platform, the desktop app and
garam's public list share (ADR-0431 decision 11): `Parse` reads a
`SKILL.md`, `Check` refuses a text no bot is given and `Sum` names a
text by its bytes. The doc comments in the package are authoritative
for each rule.

- **To be imported by** `garam-desktop/`, for a person's own skills,
  `tooling/`, for garam's public list, and garam-server's `platform/`,
  by version.
- **It judges no meaning.** It bounds a text and refuses characters a
  reader does not see; whether a skill is safe to follow is not asked.
- **It changes nothing of a body** but a carriage return before a line
  feed, so the text shown to a person is the text a bot reads.
- **Gate:** `make -C lib/skilltext ci`.
