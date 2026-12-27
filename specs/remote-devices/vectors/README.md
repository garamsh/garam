# Test vectors

Inputs with the answer every implementation gives, for [spec.md](../spec.md). They are JSON files, so that every language reads the same ones.

- A case without `refused` is taken. `refused` is the reason of the specification it is refused with, and the case breaks nothing that is checked before.
- Members of type bytes, hashes and signatures are base64url text as in Section 3.2. A signed document is an object of `document` and `signature`.
- Private keys that appear here are public by that. They MUST NOT be used for anything else.
- Every device, account and text is made up. The time of all documents is close to 1800000000000.

| File | What a case says |
|---|---|
| [documents.json](documents.json) | `encode`: the `document` that has the values of the text `json`. `names`: whether a text may name a device. `purposes`: the `input` and `hash` of `data` for a purpose. `outer`: the text `json` of the object that a signed document or an envelope travels as, and what is `read` of it |
| [list.json](list.json) | `entries`, taken from the first on by a device of `account`. Where it is refused, the last one is, and the list stays as it was: its `id`, its `newest` entry's hash and its `devices` in order. The answers are a device's. A relay refuses with `previous` what is refused here with `fork`, and takes the last entry that is sent to it again as one it has ([Section 11](../spec.md#11-the-relay)). `after`: a whole list, given to a device whose `last` entry before had this hash |
| [leaving.json](leaving.json) | A `leaving` given to a device that took `entries`, and the `device` that left |
| [key-documents.json](key-documents.json) | `next`, given to a device that holds `held` of `device`, and the `sequence` it holds after that |
| [approvals.json](approvals.json) | `offers`: an `offer` by the `new` or the `listed` side, read in an approval with this ID and way for a new device of `kind`. `numbers`: `commitment`, both offers, and the two numbers. `qr`: the `text` of a code, the offer `shown` beside it, the `scanning` device's offer and its `proof`. `byNew` says that the new device shows it. `typed`: what a person typed where `right` is waited for. `tries`: a device on which a wrong number was typed at each time of `wrong`, and that begins an approval by numbers at `at`. `joins`: the whole list as the new device `own` gets it after the approval with `listed` |
| [sessions.json](sessions.json) | A `claim` for a `session`, read by a relay that has `entries` |
| [envelopes.json](envelopes.json) | An `envelope` that comes to the device `to` at `now` by its clock. The device has `entries`, took `leaving`, and holds the private receiving keys that `keys` has for it by their numbers, each 32 bytes, of the curve of the suite that its key document in `entries` gives the number. `highest` is the highest number it took of that sender and class, 0 where it is missing. Of `kept`, all up to it are used or have ended, and nothing is kept of them. `word` is the word as it was sealed, given beside `refused` too where it could be read. For `key` and `open` a device has asked for its key, and for every reason of Section 8.4 before them it has not. `ended`: heads whose ciphertext the relay deleted, given to a device that lacks that number |
| [words.json](words.json) | A `word` as it is opened, in an envelope of its class and from a device that may say it. One that is refused is refused in every class |
| [numbers.json](numbers.json) | `steps`, one after another at the time `now`, for the `kept` numbers of one sender. A step is a word with this `number`, `until` and `id` that was opened, without `id` where that could not be read, or a number that `ended` by its head, or the `oldest` that a word of another class carried. After each, `received` is what the device tells the sender, `missing` what it asks for again, and `kept` the used numbers whose ID and receipt it still has. `again` says that the word was taken before and gets the same receipt |
| [send-approvals.json](send-approvals.json) | An `approval` by `device` of what the host's own rows give as `send`, and the `challenge` of a passkey |
