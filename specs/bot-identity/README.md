# bot-identity

How a bot acts for its owner.

Status: **Draft, v0.1.0** (not yet tagged). See [CHANGELOG.md](CHANGELOG.md).

## Overview

A bot has no authority of its own. It acts for its **owner**, a person or an organisation, within the owner's authority and narrowed for the task. It runs on a **device**, a desktop or a cluster, which authenticates once and obtains short tokens for its bots.

- **Token.** `sub` is the owner and `act` is the bot ([RFC 8693](https://www.rfc-editor.org/rfc/rfc8693.html)). The token has exactly one `aud`, lives at most 10 minutes, and has a narrowed `scope`. A `device` claim records the device. `cnf` binds the token to a key that the device's gateway holds for the bot, with DPoP (the default) or mutual TLS.
- **IDs.** A bot is `grn:<scope>/iam/bot/<opaque>`, and a device is `grn:<scope>/iam/device/<opaque>`. The token's `client_id` is the device ID.
- **One login.** A desktop's daemon keeps the owner's refresh token, bound to the device key, in the keychain or a TPM, as a key-bound login session. A cluster is registered once, and its gateways prove themselves with a workload identity: a projected Kubernetes ServiceAccount token (the default) or a SPIFFE SVID. A bot never holds a token, a key or the owner's credential.
- **Three switches.** Owner suspended, device disconnected, bot off.
- **App levels.** 0 unaware (sees the owner), 1 records (keeps and shows the actor), 2 aware (decides with the actor, enforces `aud`, `cnf` and `scope`). First-party apps must reach level 1. A token owned by an organisation or a team goes only to level 2 apps.
- **External services.** The bot acts as its owner through the owner's own OAuth connection. The gateway marks requests with a User-Agent comment, and commits carry an advisory `Acted-By` trailer.

## Files

| File | What it holds |
|---|---|
| [spec.md](spec.md) | The normative text |
| [conformance.md](conformance.md) | Checkable statements per role, grouped by app level |
| [references.md](references.md) | Sources, with URL, title, status and the date checked |
| [CHANGELOG.md](CHANGELOG.md) | Versions |

## Open questions

These are not decided in v0.1.0.

- The wire format of a desktop bot declaration, and of the broker request and answer. Only their content is fixed now.
- Profiles for the `tpm` and `cloud-instance` attestation kinds.
- How the commit hook gets the bot ID in a workspace (for example an environment variable), so that the trailer is the same everywhere.
- Push revocation signals (Shared Signals, CAEP) instead of the 10-minute lifetime bound.

## Known implementations

None conforms yet. The intended ones are:

- garam: issuer and broker.
- A desktop daemon: device and local gateway.
- sluice: an egress gateway. It is nobody's audience and verifies no token. It obtains a token for each workspace and connection from a broker, puts it in one header, and keeps it for at most 5 minutes.
- mvmd: runs workspaces. It gives a VM no identity. On a cluster, a bot is known by its Sandbox UID and the `sandbox.garam.sh/principal` annotation. The mvmd node API is a level 0 app today. An operator should set its token lifetime cap to 10 minutes.
- codehub: an app, at level 0 today.
