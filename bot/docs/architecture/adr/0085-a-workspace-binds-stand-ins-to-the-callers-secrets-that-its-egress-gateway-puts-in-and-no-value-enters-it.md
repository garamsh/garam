# ADR 0085: A workspace binds stand-ins to the caller's secrets that its egress gateway puts in, and no value enters it

> Status: accepted
> Date: 2026-12-13

Decided for garamsh/garam#2485, the second part, after garam ADR-0263 (the desktop keeps each HTTP secret in mvmd's egress gateway as a caller-owned secret).

## Context

- mvmd's Machine API keeps a caller's secrets outside every Machine, and a Machine's spec binds a placeholder the Machine sends to one of them by name; the egress gateway puts the value in place of the placeholder, in a request to a host the secret is allowed for alone (mvmd ADR 0081 items 6 and 7, MA-51 to MA-53, spec release 4).
- Interface 3 had a field for the gateway's hosts (GATE-1, ADR 0077) and none for a binding, so a caller of the naru Machine provider could hand a workspace a secret only as a value in `Env` or a file, inside the workspace.
- garam's rule is that an API key lives outside the bot (garam#2715's decisions), and the desktop's secrets are to reach a bot on mvmd that way (garam#2467, #2485).

## Decision

1. **Interface 3 carries the binding.** Release 0.12.0 adds `Spec.SecretBindings`, each a `{Placeholder, Secret}`, and `Capabilities.SecretBindings` (GATE-2). The form is the Machine API's own: a placeholder of 1 to 256 visible ASCII characters that neither is nor holds another, a secret's name that is a DNS label, at most 64, so the naru provider writes them as given and the Machine API's create comparison stays `SameSpec`'s.
2. **The binding holds a name, never a value.** "`Spec` has no field for a secret" still holds: a binding names a secret the caller keeps in its gateway through the Machine API, which interface 3 does not reach. Putting the value there is the caller's, as garam ADR-0263 does for the desktop.
3. **The naru provider maps it one to one.** A binding to a secret the caller does not hold (422 `secret-not-found`) is `ErrInvalid`, since the caller named it. A read answers the bindings as written.
4. **Every other provider refuses it.** The Pod, container, host sandbox and mvmd runtime providers have no egress gateway, so a spec with a binding is `ErrUnsupported`, never run without it: a bot that sends a stand-in through no gateway would send the stand-in itself and fail, silently. The same release has them refuse `GatewayHosts` as GATE-1 already required and they did not.
5. **The suite holds it with a secret the caller holds.** `conformance.Subject.BoundSecret` names one, so the kept case runs against naru's `machineapifake` with a secret put first.

## Consequences

- A caller of the naru Machine provider can give a workspace a secret it never holds. From mvmd's spec release 7 the caller puts the value sealed to a gateway key, so the Machine API's records hold it sealed, and it is plaintext only in the gateway that opens it and to whoever holds that key's private half, root on the gateway's host among them (mvmd machines.md, "Where a secret's value is plaintext", mvmd ADR 0104). A binding names the secret either way, so this release does not depend on which.
- The bindings are part of the Machine's spec, so a change of them is a different spec: `Create` of the same name answers `ErrConflict`, and a caller that wants new bindings makes the workspace again. The Machine API has no update of a spec yet (garamsh/mvmd#884). A caller that must take a secret back at once deletes the secret it bound rather than waiting for a new workspace: the gateway then refuses a request that needs it (MA-53).
- No caller sets bindings yet. The PC daemon setting a Bot's bindings from the desktop hub's `secret.use` check, with the daemon linking the naru provider on a single host, is garam#2485's next part. There the daemon calls the Machine API with the caller certificate and key the hub hands it over interface 12 and keeps in memory alone, renewing and registering nothing itself (the decision on garam#2485, 2026-12-13, option (a)).

## Rejected

- **A value in the spec that the provider puts in the gateway itself.** The provider would hold every secret it binds, and interface 3 would carry values, which it never has; the caller already has the Machine API to put them.
- **Bindings ignored where there is no gateway.** A spec the provider cannot serve is refused across interface 3 (SOCK-1, LABEL-1), and a workspace that holds a stand-in where the caller expected a gateway fails in a way no one sees.

## Signs the decision was wrong

Callers bind secrets often enough that remaking a workspace for each change of a grant costs them its data, before the Machine API can update a spec; or a second gateway appears whose binding is not a name and a placeholder.
