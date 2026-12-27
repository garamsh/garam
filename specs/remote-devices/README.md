# remote-devices

How a person's own devices use the bots of their computer through a server that cannot read what they say.

Status: **Draft, v0.1.0** (not yet tagged). See [CHANGELOG.md](CHANGELOG.md).

## Overview

- **Devices sign themselves into a list.** A device in use approves a new one, by a QR code or two typed numbers, and both check each other. The server stores the list and can add nobody to it.
- **Everything signed is one form of JSON**, the same bytes from every language, and each signature says what it is for.
- **What passes is sealed from one device to one other** with HPKE and signed by the sender. The server sees who, when and how much.
- **Three classes**: `kept` arrives once, `live` is dropped when it is late, and of `latest` only the newest counts.
- **A closed table of words** says what one device may ask of another, with a JSON Schema for each.
- **The host decides.** What it does not serve to a device it does not tell of either.

## Files

| File | What it holds |
|---|---|
| [spec.md](spec.md) | The normative text |
| [words.schema.json](words.schema.json) | The shape of every word, normative |
| [vectors/](vectors/README.md) | Test vectors: what is taken and what is refused, for every language |
| [vectors.go](vectors.go) | The vectors as a Go module without dependencies, `github.com/garamsh/garam/specs/remote-devices`, so that tests in Go can take them at a pinned version |
| [conformance.md](conformance.md) | Checkable statements per role |
| [references.md](references.md) | Sources, with URL, title, status and the date checked |
| [CHANGELOG.md](CHANGELOG.md) | Versions |

## Open questions

- A suite with a post-quantum key exchange. It takes the next number once each platform's library has it.
- Pictures and files.
- Changing a device's name without approving it anew.

## Known implementations

None yet. garam's desktop app, phone app, web and server are the intended ones.
