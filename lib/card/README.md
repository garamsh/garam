# lib/card

The card a bot asks a person with (ADR-0432): what it holds, what a bot
may put in one, which answer it takes and the digest a press names. The
doc comments in the package are authoritative for each rule.

- **To be imported by** garam-server's `platform/`, by version, and by
  `garam-desktop/`. `bot/` imports nothing outside itself, so
  `bot/api/hubtool` holds the tool's words and these hold its rules.
- **It decides nothing of permission.** It takes facts and an effect as
  given; whoever keeps the card looks each ID up as the bot, and checks
  what a press does for the person pressing.
- **A card keeps no connection open.** `Schema` writes it in MCP's
  elicitation form so the data fits that standard; nothing sends it.
- **Gate:** `make -C lib/card ci`.

## Adding a kind

1. Add the `Kind` here and say in `Check` what a bot gives for it.
2. Add it to the tool's kinds in `bot/api/hubtool/ask.go`.
3. Give each keeper its facts, its effect and what a press does.
4. Draw it in `lib/design`; an app without that shows no button.
