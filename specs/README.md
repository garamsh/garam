# specs

Neutral, versioned specs. garam, Cowork, codehub, sluice and mvmd follow them, and so can any other implementation. A spec here says what every party can see: the names, formats and behaviour. It does not say how one product implements them.

## Layout

Each spec has its own folder:

| File | What it holds |
|---|---|
| `<spec>/README.md` | Overview, status and version |
| `<spec>/spec.md` | The normative text |
| `<spec>/conformance.md` | Checkable statements, grouped by role |
| `<spec>/CHANGELOG.md` | The spec's versions |
| `<spec>/references.md` | Sources cited, each with URL, title, status and the date it was checked |

[AGENTS.md](AGENTS.md) has the rules for editing.

## Specs

| Spec | Status | What it covers |
|---|---|---|
| [bot-identity](bot-identity/) | Draft v0.1.0 | How a bot acts for its owner: the bot's ID, the delegated token, the owner's one login, the switches that stop a bot, and what an app does with the token |
| [remote-devices](remote-devices/) | Draft v0.1.0 | How a person's own devices use the bots of their computer through a server that cannot read them: the signed list, the approval, the sealed envelope and the words |
| [sandbox-capabilities](sandbox-capabilities/) | 1.0.0-rc.4 | How a Kubernetes cluster announces what its sandbox runtime can do, the names a caller uses for each, the CRDs, and the workspace node API |

## Versions

Each spec has its own [semantic version](https://semver.org/). Versions are not shared between specs. A release is a git tag `specs/<spec>/vX.Y.Z`, such as `specs/bot-identity/v0.1.0`. The tag carries the `specs/` folder path because this repository holds other code, and a Go module in a subfolder is tagged with that folder's path in front of its version. Releases cut before the specs moved here are tagged with the same version under the new name. A spec is a draft while its major version is 0.

- Patch: wording only. No party has to change anything.
- Minor: a compatible addition, such as a new optional claim or a new conformance statement at a level above 0.
- Major: anything that makes a party that conformed before stop conforming.

## Changing a spec

1. Open a pull request against `main`. Change only one spec in a pull request.
2. Add the change under an `(unreleased)` heading in that spec's `CHANGELOG.md`.
3. Keep `spec.md`, `conformance.md` and `references.md` consistent with each other in the same pull request.
4. After merge, the lead tags the release. Contributors do not tag.
