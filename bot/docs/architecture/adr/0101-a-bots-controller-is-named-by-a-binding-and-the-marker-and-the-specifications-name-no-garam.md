# ADR 0101: A Bot's controller is named by a binding, and the marker and the specifications name no garam

> Status: accepted; built (garamsh/garam#2276, #2277); the `ai.garam.sh` it names retired by garam ADR-0347
> Date: 2026-12-17

Steps 1 and 2 of the move ADR 0051 orders (§The order), pulled into the first release by sauce on 2026-12-16 (garamsh/garam#2343, row 6-1): the operator becomes a product an organization installs (garamsh/garam#2963), so the names an organization's cluster stores are fixed before any is installed.

## Context

- Interface 1's ownership marker named garam: `bot.garam.sh/managed-by` took `garam` or `cluster`, and a garam-owned object carried garam's cluster record GRN and declaration in `bot.garam.sh/cluster`, `bot.garam.sh/declaration` and `bot.garam.sh/declaration-generation`. Its Go types had `MarkGaramOwned`, `OwnerGaram` and `GaramDeclaration`, and TOOL-1's entry with neither credential was the `garam` mode.
- Interfaces 6, 7 and 8 named garam as the one controller: interface 6's token was "the bot's garam token", and interface 8's mode and requirements were `garam` and GARAM-1 to GARAM-3.
- The runtime took `--mailbox-url`, `--mailbox-origin`, `--garam-root-file` and `--bot-grn`, and the manager `--mailbox-url`, `--mailbox-origin`, `--garam-root-configmap`, `--garam-root-key`, `--bot-https-proxy` and `--bot-no-proxy`, and computed a garam-owned Bot's GRN from the marker. Its reasons were `WaitingForConnectorTrust` and `WaitingForGaramRoot`.
- Interface 11, the controller-neutral message source of ADR 0051 decision 2, is not in the first release: its issues were folded into garamsh/garam#2131, which the board holds for the next release. The one message source a controller serves is garam's mailbox (garam ADR-0194), whose messages are signed by garam's machine origin.
- No place has installed `v1alpha1`. The first release is the first install.

## Decision

1. **The marker names a controller binding.** `bot.garam.sh/managed-by` takes `cluster` or the name of a controller binding, a DNS label other than `cluster` (interface 1's OWN-1). A controller-owned object carries `bot.garam.sh/source`, its record at the controller, 1 to 256 visible ASCII characters that the place compares and passes on but never parses, and `bot.garam.sh/source-generation` (OWN-2). `ManagementOf` answers `Controller()` and `Source()`, and `MarkControlled` writes the marker. Interface 1's release 0.14.0.
2. **No old name is kept.** `bot.garam.sh/cluster`, `bot.garam.sh/declaration` and `bot.garam.sh/declaration-generation`, `MarkGaramOwned`, `OwnerGaram` and `GaramDeclaration` are removed, with no alias and no deprecation. A release does not admit this change; it is made once, before the first install, so no reader or writer meets both forms.
3. **The modes say controller.** TOOL-1's entry with neither credential is the controller mode, issued by the Bot's controller. Interface 8's GARAM-1 to GARAM-3 are CTRL-1 to CTRL-3, interface 7's and interface 12's `garam` tools controller-mode tools, and interface 6's token the controller's token, served by the server's controller binding (release 0.5.0). The fixture's `bot` takes `--owner cluster|<binding>`. No wire value of interfaces 6, 7, 8 or 12 changes. Interface 5's `ai.garam.sh` and garam's ADRs move to non-normative notes.
4. **The runtime reaches its controller through one binding file.** `--controller-binding-file` replaces the four mailbox flags. The file is JSON, `{name, messageSourceUrl, messageOrigin, trustFile}`, every member required and no other admitted. A Bot whose marker names that binding long-polls `messageSourceUrl` for its messages, at the address its marker's `bot.garam.sh/source` gives, with the controller's token it exchanges at `--connector-url`, trusting `trustFile`, and checks each message's signature against `messageOrigin`. A Bot of another binding, or of the cluster, given a binding file is refused `BotInvalid`; a Bot given none runs on its inbox. `--connector-url` and `--credential-file` keep interface 6's meaning.
5. **The message source is garam's mailbox protocol until interface 11.** The runtime keeps the long poll, the proofs and the message signature it served garam with, behind the binding, as the binding's message source. Interface 11 replaces it in garamsh/garam#2131; the binding file is where its URL and keys go then.
6. **The manager's reasons are one.** `WaitingForControllerTrust` replaces `WaitingForConnectorTrust` and `WaitingForGaramRoot`: a Bot waits for the connector's trust, or for its binding's.

## Rejected alternatives

- **Deprecate the old names and write both, as garamsh/garam#2277 first asked.** Nothing installed reads the old names, and keeping them would carry garam's names in every organization's cluster until `v1alpha2`. The board's rule for the first release is no aliases.
- **Keep a GRN form in the marker, opaque or not.** A GRN is garam's, and ADR 0051 decision 1 has the place name none. The source is what the controller says it is; garam's connector chooses the GRN (garam ADR-0332).
- **Build interface 11 first.** It is held for the next release; the binding file carries its place, so adding it changes the file and no flag.

## Consequences

- The manager's operator ADR 0113 gives a Bot its binding file and its trust.
- garam's connector, the default cluster and the desktop read and write the marker as garam ADR-0332 says.
- garamsh/garam#2276's interface 11 client suite and its end-to-end run of a binding named `example` against interfaces 6 and 11's reference servers wait for interface 11.

## Signs the decision was wrong

- A controller needs to name more than one record per object, or needs the place to read its source.
- A place needs one Bot reachable by two controllers.
