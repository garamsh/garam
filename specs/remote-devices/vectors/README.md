# Test vectors

Inputs with the answer every implementation gives, for [spec.md](../spec.md). They are JSON files, so that every language reads the same ones.

- A case without `refused` is taken. `refused` is the reason of the specification it is refused with, and the case breaks nothing that is checked before.
- Members of type bytes, hashes and signatures are base64url text as in Section 3.2. A signed document is an object of `document` and `signature`.
- Private keys that appear here are public by that. They MUST NOT be used for anything else.
- Every device, account and text is made up. The time of all documents is close to 1800000000000.

| File | What a case says |
|---|---|
| [documents.json](documents.json) | `encode`: the `document` that has the values of the text `json`. `names`: whether a text may name a device. `purposes`: the `input` and `hash` of `data` for a purpose |
| [list.json](list.json) | `entries`, taken from the first on by a device of `account`. Where it is refused, the last one is, and the list stays as it was: its `id`, its `newest` entry's hash and its `devices` in order. A relay refuses with `previous` what is refused here with `fork`. `after`: a whole list, given to a device whose `last` entry before had this hash |
| [leaving.json](leaving.json) | A `leaving` given to a device that took `entries`, and the `device` that left |
| [key-documents.json](key-documents.json) | `next`, given to a device that holds `held` of `device`, and the `sequence` it holds after that |
| [approvals.json](approvals.json) | `offers`: an `offer` by the `new` or the `listed` side, read in an approval with this ID and way for a new device of `kind`. `numbers`: `commitment`, both offers, and the two numbers. `qr`: the `text` of a code, the offer `shown` beside it, the `scanning` device's offer and its `proof`. `byNew` says that the new device shows it. `typed`: what a person typed where `right` is waited for. `tries`: a device on which a wrong number was typed at each time of `wrong`, and that begins an approval by numbers at `at`. `joins`: the whole list as the new device `own` gets it after the approval with `listed` |
| [sessions.json](sessions.json) | A `claim` for a `session`, read by a relay that has `entries` |
