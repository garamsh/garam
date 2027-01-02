# Changelog

Versions of the bot-identity spec, [semver](https://semver.org/). A release is the tag `specs/bot-identity/vX.Y.Z`.

## 0.1.0 (unreleased)

First version.

- Delegation model. `sub` is the owner, who is a person or an organisation (a team is an organisation-type principal). `act` is the bot. The `device` claim records the desktop or cluster the token came from.
- Bot ID `grn:<scope>/iam/bot/<value>` and device ID `grn:<scope>/iam/device/<value>`.
- Bot token: one `aud`, at most 10 minutes, a narrowed `scope`, and `cnf` bound to a gateway-held key per (workspace, bot, connection). Two profiles: DPoP (`cnf.jkt`, the default) and mutual TLS (`cnf.x5t#S256`, for clients that cannot send DPoP proofs). Level 2 apps enforce whichever is present.
- `client_id` is the device ID and equals `device.id`. On a cluster, all node gateways share the cluster device's `client_id`.
- Devices: one key-bound login session per desktop or one registration per cluster, a non-exportable device key, open kinds (`desktop`, `cluster`), and an attestation slot following RFC 9334 (`none`, `spiffe`, `k8s-sa`; `tpm` and `cloud-instance` reserved). Attestation results are carried by draft-ietf-oauth-attestation-based-client-auth-12.
- Desktop: the owner's refresh token is bound to the device key, is kept in the keychain or a TPM (RECOMMENDED), and expires after 90 days unused. Bots are declared automatically. There is one socket pair per bot.
- Cluster: the gateway proves its identity with a workload identity. Both a SPIFFE SVID and a projected Kubernetes ServiceAccount token (OIDC federation) are accepted, and the install chooses. A bot never has a SPIFFE ID. The broker checks the Sandbox UID and principal against its own record.
- Token exchange: `subject_token` is the device's access token, `actor_token` identifies the bot, and the issuer reads the owner from its record of the bot. Scope values are the target service's action names, and a request with no scope is refused.
- IDs: `grn-scope` is the organisation slug, or `root` for a personal bot outside an organisation. The bot ID stays opaque, and an organisation's name for a bot is a separate display alias.
- A token whose owner is an organisation or a team is issued only for level 2 audiences.
- Delegation chains: audit only, at most 4 `act` objects.
- Three switches: owner suspended, device disconnected, bot off. The issuer's own paths MAY block at once. A gateway caches a token for at most 5 minutes. Other systems accept a token for at most 10 minutes.
- App levels 0, 1 and 2. First-party apps must reach level 1.
- AuthZEN: `context.actor` MUST be sent, and `context.device` SHOULD be.
- External services: the broker answers the owner's connected token. The User-Agent comment `(bot <bot-id>; owner <owner-id>)`, the advisory `Acted-By` commit trailer and the `acted-by` metadata key.
- Conformance statements ISS-1 to ISS-35, DEV-1 to DEV-10, GW-1 to GW-12, BOT-1 to BOT-2, APP-1 to APP-17 and EXT-1 to EXT-6. ISS-7, ISS-14, ISS-15, ISS-33, DEV-1, DEV-3, DEV-5, APP-12 and APP-14 are withdrawn and replaced by ISS-34, ISS-29, ISS-30, ISS-35, DEV-10, DEV-9, DEV-8, APP-17 and APP-16.
- SANDBOX-CAP is cited in MICA's repository, which keeps that spec,
  at 1.0.0-rc.11.
