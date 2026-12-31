# Remote devices

Version 0.1.0, Draft. See [README.md](README.md) for status and [CHANGELOG.md](CHANGELOG.md) for changes. Sources are in [references.md](references.md).

## 1. Introduction

A person runs bots on a computer of their own and uses them from their other devices. A server carries what the devices say to each other and cannot read it. This spec fixes what the devices and the server exchange, to the byte: who belongs to the group of devices, how a new one is approved, how one device seals something for another, and what may be asked.

### 1.1 Notational conventions

The key words "MUST", "MUST NOT", "REQUIRED", "SHALL", "SHALL NOT", "SHOULD", "SHOULD NOT", "RECOMMENDED", "NOT RECOMMENDED", "MAY", and "OPTIONAL" in this document are to be interpreted as described in BCP 14 [RFC2119] [RFC8174] when, and only when, they appear in all capitals, as shown here.

`a ‖ b` is the bytes of `a` followed by the bytes of `b`. `SHA-256` is [FIPS180-4], `HMAC` is HMAC-SHA-256 [RFC2104]. JSON is [RFC8259].

### 1.2 Out of scope

- How a person signs in to the relay.
- The paths and statuses of the relay's API. [Section 11](#11-the-relay) says what a relay does, and not by which route.
- What a screen looks like.
- Content an attacker reads on a device it controls.

## 2. Terms

- **Device**: one installation of an app, or one browser profile, with keys of its own.
- **Host**: a device that runs bots, holds their chats and decides every request.
- **Viewer**: a device that asks a host.
- **Relay**: the server that stores and carries what devices send. It is not trusted with content and can approve nothing.
- **Owner**: the one person all devices of a list belong to.
- **List**: the signed chain of entries that says which devices belong together ([Section 5](#5-the-list-of-devices)).
- **Envelope**: one sealed message from one device to one other ([Section 8](#8-envelopes)).
- **Word**: what an opened envelope says ([Section 10](#10-words)).

## 3. Encoding

### 3.1 Documents

Everything that is signed or hashed is a **document**: a JSON object in one fixed form, UTF-8 encoded. The form is that of the JSON Canonicalization Scheme [RFC8785], narrowed so that it needs no number formatting:

- Values are objects, arrays, strings, `true`, `false` and integers from 0 to 9007199254740991 (2^53 − 1), written in decimal digits without sign, leading zero, fraction or exponent. There is no `null`.
- No white space stands between tokens, and nothing stands before or after the object.
- Members are sorted by name. Every member name in this spec is ASCII letters and digits, so the order is that of the bytes.
- A string is well-formed Unicode. In it `"` is written `\"`, `\` is written `\\`, U+0008, U+0009, U+000A, U+000C and U+000D are written `\b`, `\t`, `\n`, `\f` and `\r`, and every other character below U+0020 is written `\u` and four lower-case hexadecimal digits. Every other character is written as itself.

A document has exactly the members this spec names for it. An optional member that has no value is left out.

A device that takes a document MUST parse it, write it again in this form and refuse it with `form` where the result differs from the bytes it was given, or where a member is missing, unknown, repeated or of another type. It MUST check signatures and hashes over the bytes as they came.

### 3.2 Values

- **Bytes** are base64url without padding [RFC4648]. A decoder MUST refuse padding, any other character, and unused bits that are not zero.
- **Times** are integers: milliseconds since 1970-01-01T00:00:00Z, leap seconds not counted.
- **Hashes** are the 32 bytes of SHA-256, 43 characters as text.
- **P-256 public keys** are the 65 bytes of the uncompressed point [SEC1], 87 characters. **X25519 public keys** are the 32 bytes of [RFC7748], 43 characters.
- **ECDSA signatures** are the 64 bytes `r ‖ s`, each 32 bytes big-endian, as in ES256 of [RFC7518] Section 3.4. A platform that gives the ASN.1 form converts it. Either value of `s` is accepted, so a signature MUST NOT be used as an identifier.
- **A name** is 1 to 64 Unicode code points and MUST NOT hold one of: U+0000 to U+001F, U+007F to U+009F, U+00AD, U+061C, U+115F, U+1160, U+200B to U+200F, U+2028 to U+202E, U+2060 to U+206F, U+3164, U+FEFF, U+FFA0.
- **An account** is 1 to 200 printable ASCII characters (U+0021 to U+007E). The relay gives it, and it is the same for every device of the owner.
- **A random ID** is 16 bytes from a cryptographic random source, 22 characters.

### 3.3 Purposes

A signature, a keyed hash and every hash this spec names starts with a text that says what it is for. The **input** of purpose `P` over bytes `D` is

`"remote-devices/v1/" ‖ P ‖ 0x00 ‖ D`

with the texts in ASCII.

| Purpose | Over | Made with |
|---|---|---|
| `device-id` | the identity key's 65 bytes | SHA-256 |
| `list-entry` | a list entry | SHA-256; the signer's approval key |
| `key-document` | a key document | the device's identity key |
| `approval-offer` | an offer | SHA-256; the offering device's identity key |
| `approval-commit` | an offer | SHA-256 |
| `approval-qr` | two offer hashes | HMAC with the code's secret |
| `approval-numbers` | two offer hashes | SHA-256 |
| `envelope` | an envelope's head | the sender's identity key |
| `seal` | a head without `ciphertextHash` and `enc` | nothing: it is HPKE's `info` |
| `send-approval` | a send approval | the approval key |
| `leaving` | a leaving | the browser's identity key |
| `session` | a session claim | the device's identity key |

ECDSA is P-256 with SHA-256 [FIPS186-5] over the input. What was signed for one purpose is therefore refused for another. The version in the text is the version of the format, and changes with the member `v`.

A **signed document** travels as a JSON object with two members, `document` (the document's bytes) and `signature`, both as text by Section 3.2. This outer object is not itself signed, and its form is free: a device that reads one MUST pass over a member it does not know. The `keyDocument` of a device object ([Section 4.2](#42-the-device-object)) is part of a document, so Section 3.1 holds for its two members.

### 3.4 Versions

Every document has the member `v`, which is 1. A device refuses any other with `version` and tells the person that an app has to be updated. A member is never added to a document of version 1.

## 4. Devices and keys

### 4.1 Keys

A device makes three key pairs itself.

| Key | Algorithm | For |
|---|---|---|
| Identity | ECDSA P-256 | envelopes, key documents, offers, a session claim, a leaving |
| Approval | ECDSA P-256, or a passkey for a browser | list entries and send approvals, and nothing else |
| Receiving | X25519 for suite 1, ECDH P-256 for suite 2 | what others seal to |

- The private keys MUST NOT leave the device and MUST NOT go into a backup.
- The approval key SHOULD be held so that the system asks for the person at each use. Where the system cannot do that, the app MUST ask for the person itself.
- A device that is approved again, on the same list or another, MUST make new keys. So a device that lost its counters is a new device.

A device's **ID** is the hash of purpose `device-id` over its identity key.

### 4.2 The device object

A device is described by one object, the same in an offer and in the entry that adds it.

| Member | Value |
|---|---|
| `approvalKey` | an approval key object. Left out only for a browser without a passkey that checks the person |
| `identityKey` | a P-256 public key |
| `keyDocument` | the device's first key document, as a signed document |
| `kind` | `pc`, `phone` or `browser` |
| `name` | a name |
| `role` | `host`, `viewer` or `both` |
| `suites` | the suite numbers the device opens, most wanted first, 1 to 8 of them, each from 1 on and none twice |

An approval key object is one of:

| `alg` | Other members |
|---|---|
| `p256` | `key`, a P-256 public key |
| `webauthn-es256`, `webauthn-rs256` | `credential` (the credential ID, 1 to 1,023 bytes), `key` (the DER SubjectPublicKeyInfo of [RFC5280], as WebAuthn's `getPublicKey()` gives it), `origin` (the origin, as in client data) and `rpId` |

- A `phone` and a `browser` have the role `viewer`. A `pc` has any role.
- A `pc` and a `phone` have a `p256` approval key. A `browser` has a `webauthn-` one or none.
- An RSA key has a modulus of 2,048 to 4,096 bits and the exponent 65537.
- Every P-256 key is a point on the curve and not the point at infinity. A SubjectPublicKeyInfo is DER with nothing after it, names the curve P-256 or RSA by its identifier alone, and holds an uncompressed point where it is a curve's: writing the key again gives the same bytes. The receiver MUST check this before it uses the key for anything.
- A device whose role is `host` or `both` names suites 1 and 2 at least.
- A role, a name, a kind and the suites are changed only by approving the device anew.

A device object that breaks one of these is refused with `device`, whoever signed for it.

### 4.3 Key documents

| Member | Value |
|---|---|
| `account` | the account |
| `at` | when it was made |
| `device` | the device's ID |
| `keys` | 1 to 4 objects, each with `key`, `number` and `suites` |
| `sequence` | from 1, higher in each new document |
| `v` | 1 |

It is signed by the device's identity key.

- `number` names a receiving key for good. It starts at 1 and a new key has a number higher than any before it. Against the last document it took from that device, a reader MUST refuse with `device` one that has another key under the same number, or a new number that is not higher than all of the last one's.
- `key` is the public key in the form its suite takes: for suite 1 an X25519 public key, for suite 2 a P-256 one. No key serves both, so a device that opens both has one of each.
- A key document with a key that is no public key of its suite is refused with `device`: one of another length, and for suite 2 one that is not uncompressed, not on the curve or the point at infinity. X25519 takes any 32 bytes, so a key that gives a shared secret of zeros is found as it is used: HPKE's check ([RFC9180] Section 7.1.4) MUST be made. A sender then seals nothing, as where there is no suite, and a recipient refuses the envelope with `open`.
- A suite stands in one key of a document at most. Every suite of the device's entry stands in one. A reader passes over a suite it does not know.
- A device MUST refuse a document whose `sequence` is lower than that of the last it took from that device (`sequence_low`), and one with the same `sequence` and other bytes (`sequence_same`). The first document it holds is the one in the entry.
- Where the bytes are the same nothing changes.

A device that is on makes new receiving keys each 7 days, one for each suite it opens. It first takes what waits for it, then publishes the new document, and destroys the old private keys 8 days after that. A device that was off for longer does so as it next connects, in the same order.

## 5. The list of devices

### 5.1 Entries

| Member | In | Value |
|---|---|---|
| `account` | both | the account |
| `at` | both | when it was signed |
| `device` | both | for `add` a device object, for `remove` a device's ID |
| `op` | both | `add` or `remove` |
| `previous` | all but the first | the hash of the entry before |
| `sequence` | both | 1 for the first entry, then one more each time |
| `signer` | both | the ID of the device whose approval key signs |
| `v` | both | 1 |

An entry's **hash** is that of purpose `list-entry` over the document. The signature is not part of it. The hash of the first entry is the **list's ID**, and that of the last is what the list's state is known by.

### 5.2 Rules of a list

A device takes entries in order and MUST refuse one that breaks a rule. A refused entry changes nothing. The rules are judged from the chain alone: a browser that left or that a host voided is still listed for them, counts among the 32 and is removed by an entry like any other. So every device comes to the same list.

| Rule | Refused with |
|---|---|
| The first entry has `sequence` 1, no `previous`, `op` `add`, and is signed by the device it adds | `first` |
| Every other entry names the hash of the entry before it, and its `sequence` is one more | `previous` |
| `account` is the owner's | `account` |
| `signer` is listed at that point: added and not removed | `signer` |
| `signer` is not a browser | `signer_kind` |
| The signature is by the signer's `p256` approval key | `signature` |
| An added device's object keeps Section 4.2, and its `keyDocument` is signed by its identity key, names its ID, the account and all its suites | `device` |
| An added device's ID was never in the list | `device_known` |
| A removed device is listed at that point | `device_unknown` |
| At most 32 devices are listed at once | `too_many` |

- The person confirms each entry a device signs, with that device's approval key.
- A device takes its own entry only once the relay took it.
- Two devices that remove each other leave the entry the relay took first. The other names an entry that is no longer the last, so it is refused.
- A device that signed an entry the relay refused as out of date MUST take and check the new entries, show the person what changed and ask again. It MUST NOT sign again by itself.

### 5.3 Following a list

- A device keeps the last entry it took across restarts and takes only entries that go on from it. A list that does not hold it is refused with `older`.
- A device that starts takes the list first, then the key documents and only then the envelopes.
- Two entries that both keep Section 5.2 and name the same `previous` are a **fork** (`fork`), which only the relay or a copied key can make. Only a device judges it. Two devices may well sign on top of the same entry, so the relay refuses the later one with `previous` and gives out neither a second chain nor that entry. A host that sees one MUST stop all remote use and MUST NOT begin again by itself: the owner chooses at the host.
- A host that is told of an entry it does not have, by the member `list` of an envelope ([Section 8.4](#84-opening)), MUST stop all remote use and ask the relay for the list. Where the list then has no such entry, the host shows which device named it. It goes on once it has the entry, or once that device is removed at the host.

### 5.4 Removal

From the moment a host took a removal it opens nothing from the removed device and seals nothing to it. It says so to each viewer with the word `list.confirmed`. A viewer MUST NOT show a removal as done at a host before that word came from it.

A device that learns of its own removal deletes its keys and what it kept.

### 5.5 A new device is told of

Each device that takes an entry that adds one tells the person, by a notice that does not go away by itself and that names the new device, its kind and the device that signed, with a way to remove it.

### 5.6 A browser's leaving

A browser signs its own leaving as it is approved, and gives it to the relay. Its members are `account`, `device` (its ID), `entry` (the hash of the entry that added it) and `v`. It is signed by the browser's identity key for purpose `leaving`.

The relay gives it to every device once the browser is signed out. From then on a device opens nothing from the browser and seals nothing to it, as for a removed one. The list itself does not change (Section 5.2). The signature is all it takes: neither the time nor who hands it out matters. A leaving of a device that is not a browser, or whose `entry` is not the one that added the device, is refused with `device`, and one of a device that is not listed with `device_unknown`. A device keeps a leaving it took beside the list for as long as the browser is listed. It is no entry of the chain. The next device that signs an entry for another reason SHOULD first add one that removes the browser, with the person's confirmation of both.

### 5.7 A browser that is not used

A browser is void at a host 30 days after the last `opened` word ([Section 10.7](#107-browsers)) that the host counted. This is judged by each host by itself. A host that voided a browser answers it `released`, seals nothing else to it and never takes it back, whatever comes later. The clock rules are:

- An `opened` counts at the time in its head, and never later than the host's own time.
- Before the first `opened` it counts from when the host took the entry that adds the browser.
- A host that starts reads the waiting `opened` words before it judges. What else waited from a browser it takes only then.
- Where the host's clock and the time the relay gives differ by more than 5 minutes, the host refuses browsers with `clock` and voids none.
- Where the host's clock goes back, it counts from the latest time it held while the two agreed.

### 5.8 Beginning anew

With every device lost, the owner begins a new list on a new device. The relay takes the first entry of a new list only from a session signed in within the last 10 minutes, and only where the request names the last entry of the list it takes the place of. The 10 minutes count from when the person signed in, and not from when the session was made of that sign-in. The session is one that is bound to a key of an app's, so a page begins no list. Another device joins it by an approval, with new keys, and then leaves its old list. A device MUST NOT open a window, show a notice or offer a button because the relay says that there is a new list. A phone's home has one exception: it may say that the account's list is not the one the phone is in, in a line the person presses to see the ways on. That line changes no screen by itself and deletes no key; the relay's word alone does neither.

## 6. Approving a device

### 6.1 Common rules

- An approval is begun on a listed device that is not a browser, by the person, in the app's settings. It MUST NOT begin from a link, a notice or a code read outside the app.
- The person first chooses what they add: a phone, a PC or a browser. This is the member `adds` of the listed device's offer. A new device of any other kind is refused with `kind`.
- It has a random ID, which the listed device draws, and ends 2 minutes after it began, by each device's own clock from when that device first took part. It works once: each step of Section 6.3 or 6.4 is taken once and in that order. A step that comes later than the 2 minutes, or a second time, is refused with `ended`, and any refusal ends the approval.
- After the checks of Section 6.3 or 6.4 the person confirms on both devices. On the listed device that takes the approval key. Its screen names the new device, its kind and its role.
- The new device then takes the whole list and MUST refuse it unless it keeps Section 5.2, holds an entry with the hash the listed device's offer names, and the entry that adds the new device comes after that one, has the device object of its own offer byte for byte, and is signed by the listed device with the approval key of its offer (`approval_list`). That device is still in the list as it is given: where it was removed since, the new device refuses the list too.

### 6.2 Offers

An **offer** says what a device is. It is signed by the identity key it holds.

| Member | Value |
|---|---|
| `account` | the account |
| `adds` | the listed device only: `pc`, `phone` or `browser` |
| `approval` | the approval's ID |
| `at` | when it was made |
| `device` | the device object. The listed device's is the one of its entry, but its `keyDocument` MAY be a newer one |
| `list` | the listed device only: an object of `hash` (of the last entry it knows), `id` (the list's ID) and `sequence` (of that last entry) |
| `random` | 32 bytes from a cryptographic random source, new for each offer |
| `v` | 1 |
| `way` | `qr` or `numbers` |

An offer is refused with `offer` where its signature does not hold, its `approval`, `account` or `way` is not that of this approval, or `adds` and `list` stand in the new device's or are missing in the listed one's.

`offerHash(o)` is the hash of purpose `approval-offer` over the offer.

### 6.3 By QR code

One of the two shows a code and the other scans it. Either may be the new one.

1. The showing device makes its offer and gives it to the relay. It draws a fresh secret of 32 bytes and shows the code.
2. The code's text is `RD1.` followed by the base64url of 81 bytes: one byte that is 1 where the new device shows it and 2 where the listed one does, the approval's ID (16 bytes), the secret (32) and the `offerHash` of the shown offer (32). That is 112 characters. It is not a URL, so that a camera app has nothing to open. The secret MUST NOT reach the relay.
3. The scanning device refuses a code that is not of the other side than itself (`code`). It takes the offer from the relay and refuses one with another hash (`offer`).
4. It gives the relay its own offer and the **proof** `HMAC(secret, input of approval-qr over (offerHash(shown) ‖ offerHash(scanning)))`.
5. The showing device refuses any other proof with `proof`, comparing in constant time.

### 6.4 By two numbers

The listed device and the new one each show and take a number of six digits. Neither needs a camera.

1. The new device makes its offer and gives the relay only its **commitment**, the hash of purpose `approval-commit` over the offer.
2. The listed device takes the commitment, and only then gives its own offer. It takes no second commitment in the same approval.
3. The new device takes the listed device's offer, and only then gives its own.
4. The listed device refuses an offer that does not match the commitment with `commit`.
5. Both work out `n`, the hash of purpose `approval-numbers` over `offerHash(new) ‖ offerHash(listed)`. The first number is bytes 0 to 7 of `n` as an unsigned big-endian integer, modulo 1,000,000. The second is the same of bytes 8 to 15. Both are written with six digits, with leading zeros.
6. The new device shows the first number and the person types it on the listed one. Only once it is right the listed device shows the second, and the person types it on the new one.

A device MUST NOT show the number it waits for. A wrong number ends the approval (`number`). Five wrong numbers within an hour end every approval by numbers on that device for an hour after the fifth, and the count is kept across restarts. A device refuses to begin one, or to take a number, in that hour with `tries`. What was typed is compared as text, so that a missing zero is a wrong number.

A new device MUST NOT go on to another approval by itself. Where the open approval is no longer the one it took part in, it stops, and it takes part in the new one only once the person asks. Otherwise the relay could begin approvals until a first number came out right.

## 7. Suites

A suite is a set of HPKE [RFC9180] algorithms, in base mode.

| Suite | KEM | KDF | AEAD |
|---|---|---|---|
| 1 | DHKEM(X25519, HKDF-SHA256), 0x0020 | HKDF-SHA256, 0x0001 | ChaCha20-Poly1305, 0x0003 |
| 2 | DHKEM(P-256, HKDF-SHA256), 0x0010 | HKDF-SHA256, 0x0001 | AES-256-GCM, 0x0002 |

The sender uses the first suite in `suites` of the recipient's entry that it can seal with and that a key of the recipient's newest key document names. Where there is none it seals nothing and tells the person that an app has to be updated.

## 8. Envelopes

### 8.1 Head

| Member | Value |
|---|---|
| `account` | the account |
| `at` | when it was sealed, by the sender's clock |
| `ciphertextHash` | SHA-256 of the ciphertext, without a purpose |
| `class` | `kept`, `live` or `latest` ([Section 9](#9-classes-and-numbers)) |
| `enc` | HPKE's encapsulated key: 32 bytes for suite 1, the 65 of an uncompressed point for suite 2. Another is refused as HPKE does not open it. A recipient MUST check that a suite 2 one is on the curve before it computes with it |
| `from` | the sender's ID |
| `key` | the `number` of the recipient's receiving key |
| `list` | the hash of the last list entry the sender took |
| `number` | from 1, counted for each sender, recipient and class |
| `suite` | the suite's number |
| `to` | the recipient's ID |
| `until` | when it ends, or 0 for one that has no end |
| `v` | 1 |

### 8.2 Body

The plaintext is the length of the word in bytes, as 4 bytes big-endian, the word ([Section 10](#10-words)) and zero bytes, up to the smallest of 1,024, 4,096, 16,384 and 65,536 bytes that holds it. So a word is 65,532 bytes at most, and a ciphertext is 1,040, 4,112, 16,400 or 65,552 bytes, its tag of 16 included.

### 8.3 Sealing

1. Fill the head but for `ciphertextHash` and `enc`. HPKE's `info` is the input of purpose `seal` over that document.
2. Seal the plaintext to the recipient's key in base mode, as one message, with empty `aad`. This gives `enc` and the ciphertext.
3. Put `enc` and `ciphertextHash` into the head and sign it with the identity key.

An envelope travels as an object of `head` and `signature` (a signed document's two members, `head` in place of `document`) and `ciphertext`, all as text by Section 3.2. The form of this object is free too, and a device that reads one MUST pass over a member it does not know.

### 8.4 Opening

A device MUST check in this order and stop at the first that fails. Nothing is opened before step 10.

| | Check | Refused with |
|---|---|---|
| 1 | The ciphertext has a size of Section 8.2, and the head's form holds | `size`, `form`, `version` |
| 2 | `account` and `to` are this device's | `recipient` |
| 3 | `from` is listed and has not left | `sender` |
| 4 | At least one of the two has the role `host` or `both` | `role` |
| 5 | The signature is by the sender's identity key | `signature` |
| 6 | `list` is the hash of an entry the device took | `list_unknown`, and Section 5.3 |
| 7 | `suite` is in `suites` of the device's own entry | `suite` |
| 8 | `ciphertextHash` is that of the ciphertext | `ciphertext` |
| 9 | The times and the number are right (Sections 8.5 and 9) | `class`, `clock`, `ended`, `seen`, in this order |
| 10 | The device has the private key `key` for the suite | `key`, and Section 9.4 |
| 11 | HPKE opens it, and the length and every zero byte are right | `open` |
| 12 | The word is known, has the shape of [words.schema.json](words.schema.json) and is one the sender may say in this class ([Section 10](#10-words)) | `unknown_word`, `word` |

A browser that the host voided is no reason to refuse its envelope here. The host opens it and answers `released` ([Section 5.7](#57-a-browser-that-is-not-used)).

### 8.5 Times

- Each envelope a device seals for a recipient has a higher `at` than the one before it to that recipient: the clock's time, or one more than the last where the clock is not past it. The last `at` is kept across restarts.
- Where the last `at` is more than 5 minutes ahead of the clock, the clock had been wrong. The sender drops that `at` and counts from the clock again, so that one wrong clock does not have it refused for as long as it was ahead. No recipient whose clock is right has taken an envelope sealed so far ahead, so an `erase` (Section 10.8) that was taken is not later than what now follows.
- The sender then seals anew every `kept` envelope that was not taken, under its number and `id` and with `until` counted from the new `at`, and sends its last `erase` again under a new number. Else one with the wrong time would be taken once that time has come.
- `at` MUST NOT be more than 5 minutes ahead of the recipient's clock (`clock`).
- `until` is after `at` (`class`), at most 7 days after it for `kept`, 2 minutes for `live` and 30 days for `latest`. Only a `latest` one may have 0. An envelope that is sealed again keeps its first `until`, but for a clock that was wrong, as above.
- An envelope whose `until` is more than 5 minutes behind the recipient's clock is refused (`ended`).
- Two connected devices compare `at` of what they get with their own clocks. Where they are more than 5 minutes apart both say that a clock is wrong.

## 9. Classes and numbers

### 9.1 Classes

| | `kept` | `live` | `latest` |
|---|---|---|---|
| For | what must arrive once | what is worth something now | a state of which only the newest counts |
| The relay holds | each, until the recipient took it or it ends | each, until it is sent or ends | the newest of each sender and recipient, until the recipient took it or it ends |
| A number that was used | opened, and its ID compared | dropped | dropped |
| A number that is missing | asked for | nothing | nothing |

Each class has its own counter for each sender and recipient. A sender MUST store the next number, and for `kept` the word with it, before it seals. A number is never given to two words.

### 9.2 `live` and `latest`

A `number` that is not higher than the highest taken of its class and sender is dropped unopened (`seen`). The highest number is kept across restarts.

### 9.3 `kept`

- A number counts as **used** once its envelope was opened and what it asked for was committed, in one transaction. An envelope that fails one of checks 1 to 11 of Section 8.4 uses none. One that passes them uses its number, also where check 12 or the host then refuses the word: a host answers with a receipt of the outcome `refused`, and a viewer only raises its `received`. So a word that one side does not know yet holds up nothing.
- The word's `id` stands for the message. The sender keeps the word, and sends it again under the same number and the same `id` until it knows that it was taken, sealed anew where the recipient's key changed.
- A used number that comes again is opened and its `id` compared. The same `id` gets the same receipt and nothing is done again. Another is refused with `number_used` and without a receipt. The sender has then lost its counters, and has to be approved anew.
- An `id` that this sender used under another number is refused with the receipt `id_used`.
- Where a word is refused, its `id` is still kept and named in the receipt, if it could be read. Where it could not, there is no receipt, and the number is used all the same.
- A device keeps the `id`, the `until` and the receipt of a used number, found by the sender and the number, until `received` is not lower than the number and `until` is more than 5 minutes behind its clock. It then forgets them: check 9 refuses whatever comes with that number, because an envelope that is sealed again keeps its `until`. Where one is sealed again with a later `until` (Section 8.5), the later one counts. A number up to `received` that has nothing kept is refused with `ended`. So what is kept is about 7 days of words.
- What an envelope changes is stored in one transaction: the highest number of its class, what is kept of a used number with its receipt, `received` and `oldest` as they came, and what the word did. The next envelope of that sender is opened after that.
- A sender MAY put another word under the number and `id` of one that the recipient has not taken: `taken_back` ([Section 10.8](#108-withdrawing)). The relay puts it in the place of the first.

### 9.4 What arrived, and what is missing

Every word carries two numbers about `kept`:

- `received`: the highest number `n` such that every number from the other device up to `n` is used or has ended. The other device then need not keep them.
- `oldest`: the lowest number the sender still keeps, or the next it will give where it keeps none. A lower number the recipient never got has **ended** and is not missing.

Both only rise. A device that is given a lower value than before, by a word that was overtaken, keeps the higher one.

A number is **missing** where a higher one, or a higher `oldest`, is known and it neither came nor ended. A head whose ciphertext the relay deleted at its end shows that the number has ended. The device MUST check it as an envelope: the form of the head, and checks 2 to 7 and 9 of Section 8.4. It ends the number only where the class is `kept` and `until` is more than 5 minutes behind the device's clock. A head of another class is refused with `class`, and one that came before that time with `not_ended`, since its envelope may still be taken. A number that was used stays used. The recipient asks for what is missing with the word `resend`.

A device that is sent an envelope for a receiving key it no longer has answers `resend` with that number and its newest key document. The sender then seals to the new key:

- each `kept` word that was not taken, with the same number and `id`;
- of `latest`, what it said last, unless it knows that it was carried out, under a new number. Such an envelope may have waited longer than the key it was sealed to was kept.

A `live` word is not sent again. Where the sender's newest key for the device is still the one that is gone, it sends nothing, since the same answer would come again.

A device that took a `kept` envelope and has nothing to say sends `ack` within a minute.

### 9.5 Waiting words

- A host that connects first takes all that waited, up to the last number the relay names for each sender, and only then acts on any of it.
- Where a number of a viewer is missing, the host does not begin by itself what came after it from that viewer. It begins it once the number came or ended, or the owner says so.

## 10. Words

### 10.1 Frame

A word is a JSON object, UTF-8 encoded. It need not have the form of Section 3.1, and is read so:

- A member that is not known is passed over, at any depth.
- An object in which a name is repeated, at any depth and known or not, refuses the word with `word`. So does text that is not well-formed Unicode.
- Objects and lists stand in one another at most 10,000 deep, the word itself counted. A word that goes deeper, in a member that is not known too, is refused with `word`. So is one with a byte order mark before it.
- Names are compared as they are written. `Outside` is not `outside`.
- A member that the schema requires and that is missing, a member it names that is `null` or of another type, and members that do not go together by it refuse the word with `word`. Nothing is taken as a value that was left out.
- An `id` that could be read is used for the receipt also where the word is refused.

| Member | Value |
|---|---|
| `word` | its name |
| `id` | a random ID, drawn by the sender |
| `answers` | in an answer, the `id` of what it answers |
| `received`, `oldest` | Section 9.4 |
| `data` | an object, by the word. Left out where the word has none |

[words.schema.json](words.schema.json) gives the shape of `data` for each word, as JSON Schema [JSON-SCHEMA]. It is normative. A reader passes over a member it does not know. A word it does not know is refused by Section 8.4. A value it does not know is read as this section or the schema says.

An ID in `data` is a string of 1 to 128 bytes that the host drew at random, so that it shows no order and no count. A host MUST NOT use an ID a viewer drew as its own.

### 10.2 The words

This table is closed. A host serves no other request.

| Word | Class | From and to | Answered by |
|---|---|---|---|
| `chat.write` | kept | viewer to host | `receipt` |
| `chat.take_back` | kept | viewer to host | `receipt` |
| `card.answer` | kept | viewer to host | `receipt` |
| `erased` | kept | viewer to host | |
| `view.get`, `view.open` | live | viewer to host | `view` |
| `chat.get`, `chat.open` | live | viewer to host | `chat.page` |
| `chat.read` | live | viewer to host | |
| `message.get` | live | viewer to host | `message.part` |
| `steps.get` | live | viewer to host | `steps` |
| `work.stop` | live | viewer to host | `work.stopped` |
| `send.open` | live | viewer to host | `send.value` |
| `send.answer` | live | viewer to host | `send.result` |
| `opened` | latest | browser to host | |
| `receipt` | kept | host to viewer, PC to PC | |
| `news` | kept | host to viewer | |
| `list.confirmed` | kept | host to viewer, PC to PC | |
| `taken_back` | kept | host to viewer, PC to PC | |
| `view`, `chat.page`, `message.part`, `steps`, `work.stopped`, `send.value`, `send.result` | live | host to viewer | |
| `refused` | live | host to viewer | |
| `erase` | latest | host to viewer | `erased` |
| `letter` | kept | PC to PC | `receipt` |
| `names` | kept | PC to PC | |
| `resend`, `ack` | live | either | |

"PC to PC" is between two devices of the kind `pc` whose role is `host` or `both`.

A host answers a request it does not serve with `refused` and one of these reasons, or a `kept` one with a `receipt` of the outcome `refused`:

| Reason | Means |
|---|---|
| `unknown` | no such bot, chat, message, card or work is served to this device |
| `answer_on_host` | only the host's own screen does this |
| `changed` | the card is not as it was shown, or was answered |
| `id_used` | the word's `id` was used before |
| `too_late` | it has begun, or ended, so it cannot be taken back or stopped |
| `value` | the send's value is wrong, used or over |
| `approval` | the send approval does not hold |
| `limit` | more than this device is given or may do now |
| `unavailable` | the host cannot answer now |
| `web_off` | this host serves no browser |
| `released` | this browser is void at this host |
| `clock` | a clock is wrong |
| `unknown_word` | the word is not known here |
| `word` | this device may not say the word, or not in this class |

A device MUST read a reason it does not know as `unavailable`.

### 10.3 What a host serves

- One set of bots is served to a device, and every word starts from it. What a host does not serve, it MUST NOT tell of in any way: not in a list, a count, a rising number, a preview, a quotation or a notice. A request that names such a thing gets the same answer, by the same way, as one that names a thing that never was.
- Every number counts only what this device is served, and has no gap where something was left out.
- In place of messages that stay on the host there is one `line` with the value `stays_on_host` for each such period in which something was said. It carries no time and no count.
- A host MUST NOT put a sign-in, a secret, a key or an environment of its own into a word, and the schema has no member for one. The words of a chat and the command and output of a step are what the host's own screen shows, so they can name a path. Before it seals one the host takes out what has the form of a secret, by the rule it has for its own screen.
- Every turn that starts because of a word from another device, a `chat.write`, an answer to a card or a `letter`, is marked at the host as begun away from it. What a host lets such a turn reach is its own rule.
- Pictures and files do not travel in version 1. An item says how many it has.

### 10.4 Lists and chats

- `view.get` asks what changed in the bots, the chats, what waits for the owner (`entries`) and the works in hand since the number `after`, or for all where that is absent. The host answers one or more `view` words with the same `number`, `page` from 1 and `pages`.
- As a device connects it asks without `after`. The answer has `whole` true, and its `have` names every chat, meeting, task, card and work the device may keep. Once every page came, the device MUST delete what is not in it. An answer in which a page is missing deletes nothing.
- A `view` is `live`, so a `live` number from a host more than one above the one before it (Section 9) says that a word was lost or is late, which may have been a change. A viewer SHOULD then ask `view.get` without `after`, once for what one answer makes good and not within 2 seconds of the last such request: at once where it shows the list, and else as it next shows it.
- At most 50 entries and 50 works are given, with `entriesTotal` and `worksTotal`.
- A **space** has a `kind`, `personal` for the owner's own or `organization`, and for an organization its `name`. A personal one has no `name`: anyone can name an organization as they like, so a viewer tells the two apart by the kind and says the personal one in words of its own. One without a kind, an organization without a name and a personal one with a name are refused with `word`. A kind the viewer does not know is read as a space that is not known, and its name MUST NOT be shown.
- An entry's `sender` has the name of the person who sent the task, the comment or the meeting that waits. The host leaves it out where no person sent it or it does not know who did. It MUST NOT put an address or an identifier of the person there.
- A name in a word, of a bot, a space, a sender or the recipient of a send, may hold characters that turn the direction of a text. They are no reason to refuse the word. A viewer MUST show each such name set apart from what stands beside it, so that it turns nothing but itself, and no character of the name may end that.
- `view.open` says that the list is on the screen. `chat.open` says so of a chat. Each is said again every 30 seconds, and holds for 60 seconds. While one holds, the host sends changes, gathered for half a second.
- A chat's items have a `place`, in the order they are shown, and a `change` that rises over the chat with each change of an item. `chat.get` asks for items with a higher `change` than `after`, lowest first, or for those before the place `before`, latest first. A page has at most 50 items and `more` where there are further ones. `gone` names items that were deleted.
- An item's `card` is what was asked under it and is never of the kind `send`. `sendWaits` is true while a send asked under it waits to be allowed, beside a `card` or without one, and says nothing of the send: not whom it is to, what it says or a file's name. The host gives the item again, without it, once the send is allowed, rejected or taken back.
- A page holds as many items as fit in one word, and at least one. A text of more than 16,384 bytes of UTF-8, or one that does not fit, is cut at a character, and its item has `textBytes`, the size of the whole. `message.get` reads on from the byte `from`.
- A step of a work is given for a chat that is open and at no other time.

### 10.5 Writing and answering

- `chat.write` has a bot or a chat, a text and the time it was written. A viewer says so where the text does not fit in one word, and sends nothing. A word that waited is the owner's words in that chat, marked with the device.
- `chat.take_back` names the `id` of a `chat.write` or a `card.answer`. What came first counts: the receipt is `taken_back`, or `refused` with `too_late` where the word has begun. A host that has not got the word yet keeps its `id` and answers `taken_back`. When the word comes it is not done, and its receipt is `taken_back` too.
- `card.answer` names the card, the digest that was shown and a button or words. The host compares the digest with its own row, and the first answer counts. The receipt has the entry as it now stands. It is for the kinds `choose` and `contact`. Any other kind is refused with `answer_on_host`. An entry whose text is cut has `here` false, since its reader has not seen the whole.
- A receipt's `outcome` is `received`, `taken_back` or `refused`. It is the only proof for a person that a host has their words. That the relay holds them is no such proof.
- `work.stop` ends after 1 minute and names the work. A work that has ended is refused with `too_late`.

### 10.6 Approving a send

A message a bot wants to send is approved for the moment, once.

1. The viewer asks `send.open` for the card. The host answers `send.value` with the recipient, the whole text, the digest and a value of 32 random bytes, which it keeps in memory for this card and this device for 2 minutes of its own clock.
2. The person reads it and presses a button: `allow_once` or `reject_once`. A viewer that cannot show the whole of it offers no button. A text too long for one word is not approved from a viewer: the answer is `answer_on_host`. `recipientSpace` is the space the recipient is in, so that the person sees where the message goes. A host that does not know it leaves it out and MUST NOT guess. A viewer then says that it is not known, and MUST NOT show it as the owner's own. The digest covers the space, so that a changed one is refused.
   The viewer signs for what this one `send.value` said, as it was shown, and for no button that its `buttons` does not name.
3. The approval key signs the **send approval**, a document of `account`, `button`, `card`, `device` (the viewer's ID), `digest`, `host` (the host's ID), `v` and `value`.
4. The host builds that document from its own rows and checks the signature over it. It marks the value as spent before it checks anything, so that one is tried once whatever comes of it, and does what its own row says.

A `p256` key signs the input of purpose `send-approval`, and `approval` has `signature`. A passkey signs a WebAuthn assertion [WEBAUTHN-3] whose challenge is SHA-256 of that input. `approval` then has `authenticatorData`, `clientDataJSON` and `signature`, as the browser gave them. The host checks that:

- `clientDataJSON` begins with `{"type":"webauthn.get","challenge":"`, the challenge, `","origin":"`, the origin of the approval key and `"`, byte for byte and followed by `,` or `}`. [WEBAUTHN-3] Section 5.8.1.1 fixes this order. It is JSON in which no name is repeated, and its `crossOrigin` is not true;
- the first 32 bytes of `authenticatorData` are SHA-256 of `rpId`, and the flags UP and UV are both set;
- the signature is by the key, over `authenticatorData ‖ SHA-256(clientDataJSON)`: for ES256 in its ASN.1 form, for RS256 with PKCS #1 v1.5 and SHA-256.

The envelope's own signature shows the identity key. "Allow always" cannot be said from a viewer.

### 10.7 Browsers

- A browser says `opened` to every host as its page is opened, and once in each day on which a person used the page. It is a `latest` word that ends after 30 days.
- A host serves a browser only where its owner turned that on at the host. Else it answers `web_off` and only counts `opened`. A browser so answered deletes what it has of that host.
- A host seals to a browser only within 5 minutes of the time of a request from it. Only `erase` and `taken_back` are sent at any time.
- A host gives one browser at most 500 messages in any 60 minutes and 2,000 in any 24 hours, and takes at most 20 send approvals from it in any 24 hours. Past that it answers `limit`. The counts are kept across restarts.
- For each send a browser approved, and where a limit on messages is met, the host tells the person at the host and by `news` on their phones, with a way to remove the browser.

### 10.8 Withdrawing

- `erase` tells a device what to delete: `items` (a chat, meeting, task, card, message, work or bot), `all` for everything of this host, and `keys` for a browser's own keys as well. `undelivered` names the `id`s of the device's own words that will not be done: the device keeps their text apart, without the bot's name, and says that they were not delivered. It sets them apart before it deletes anything.
- It has no end. A new one holds all that is not yet confirmed, so it stands in for the one before. Where that does not fit in one word it has `all` in place of `items`, and the next view gives the device what it may have. `undelivered` is at most 1,000, the newest, and is given beside `all` too.
- An `erase` is worth something for what was sealed up to its `at`, the time in its head. The device deletes what it got of the named things in envelopes with that `at` or an earlier one, and keeps what came in a later one. From then on it passes over whatever is about them in an envelope with that `at` or an earlier one, whenever it comes. It remembers this for 8 days after that `at`, which is longer than any such envelope is still taken.
- A thing the host serves again it leaves out of the next `erase`, which it sends also where nothing is left to name.
- The device answers `erased` with the number of the envelope it carried out. The host sends the newest again at each connection until then.
- A `kept` word that waits for a device and is about something withdrawn is replaced by `taken_back`, under its number and `id`.

### 10.9 News

`news` tells of an answer that ended, of something that waits for the owner, or of what a browser did (Section 10.7), with the words a notice may show if the owner chose so. Beside it the host asks the relay to wake the device. What the relay gives a push service MUST be one fixed sentence, without a word, a name or a count.

### 10.10 Between two computers

- `letter` is a message from a bot of one PC for the inbox of a bot of another. It has the sending bot's ID and name, the receiving bot's ID, a text that fits in one word, and `outside`, which says that the turn that wrote it began with words from outside the owner's devices.
- `names` is the whole of a PC's bots that others may write to, each with an ID, a name and one line. Its `revision` rises, and a lower one than the last is passed over. It is sent as it changes and as the other PC is first seen.
- A letter to a bot that is not served is refused with `unknown`. No other word of Section 10.2 is served to a PC on a bot's behalf.

## 11. The relay

A relay:

- takes an entry only where it keeps Section 5.2 and names the last entry it holds, a first one by Section 5.8, and gives entries out in order. One that has the same bytes, document and signature, as the last entry it holds was sent again: it answers as it did at first and changes nothing. An earlier entry that comes again is refused with `previous`, as any other is that does not name the last one. This is the relay's rule alone: a device that finds an entry twice in what it is given refuses the second with `previous`;
- takes a key document only where its signature holds and its `sequence` is higher than the last it holds;
- takes an envelope only from a session that claimed the sending device, where its form, size and class keep Section 8, `from` and `to` are listed and the signature holds. It refuses anything else and writes neither a head nor a ciphertext into a log;
- knows which session is which device by a **session claim**: a document of `account`, `at`, `device`, `session` (the name the relay gives the session) and `v`, signed by the identity key. A claim for another session is refused with `claim`, one of a device that is not listed or that left with `device_unknown`, one of another account with `account`, and one that another key signed with `signature`. A session claims one device and never another. A device that lost its keys and is still signed in therefore signs out and in again, and is then approved as a new device. As the old session ends, the relay gives out the leaving of a browser that was lost so;
- gives each device what was sent to it over one connection that the device opened, and never calls a device;
- first gives a device that connects all that waits, and then says so with the last `kept` number of each sender;
- deletes an envelope once its recipient said that it took it, or at `until`. Of a `kept` one that ended it keeps the signed head for 30 days, and deletes none before that to make room. The heads of what a device sent it deletes as that device is removed or leaves;
- refuses an envelope past a limit on what waits ([Section 12](#12-limits)) and says that the box is full. The three limits on envelopes that wait are counted apart from each other. A device whose role is `both` counts as a host, and a head whose ciphertext was deleted is not counted in them. Those heads have limits of their own, one for each device that sent them and one for the account. Past the first a new `kept` one of that device is refused in the same way, and past the second one of any device. The sender of a `kept` one keeps it and sends it again later, under the same number. The sender of a `live` one drops it;
- writes something on a quiet connection every 30 seconds. A device that hears nothing for 90 seconds opens it anew, after 1 second at first, doubling to 30, with a random part;
- keeps for a phone one push token, with its platform and language, given, changed and taken away by that device's session alone, and deletes it on a removal, a leaving, a sign-out and when the push service no longer knows it;
- sends a push only where a host asked one for a phone that has no open connection, makes one of those asked close together and bounds those of a day;
- may give a phone, at that phone's own session alone, a **reader token** for the part of its app that words a notice. It reads the `kept` envelopes that wait for that device and whose sender asked for it to be woken ([Section 10.9](#109-news)), the newest first, and changes nothing: nothing counts as taken and the device does not count as connected. It opens nothing else of the relay. One stands for a device, the relay keeps its hash alone, and it ends after 30 days at most;
- on a removal, a browser's sign-out or a leaving ends the device's session, its connection and its other tokens at once and deletes what waits for it;
- holds what an approval carries for 2 minutes and never changes a part once it was given.

A device takes nothing on the relay's word. That a relay checks a signature is for its own order, and no device may leave out a check because of it.

## 12. Limits

| What | Limit |
|---|---|
| Clock tolerance | 5 minutes |
| An approval | 2 minutes, once |
| Wrong numbers | 5 in an hour |
| A receiving key | changed each 7 days, destroyed 8 days after |
| `kept`, `live`, `latest` | 7 days, 2 minutes, 30 days or none |
| A stop | 1 minute |
| `kept` envelopes waiting for hosts | 200 for each host, and 32 MiB for an account |
| `kept` envelopes waiting for viewers | 1,000 for each device, and 32 MiB for an account |
| `live` envelopes waiting | 256 for each pair of a sender and a recipient, and 32 MiB for an account |
| Heads of `kept` envelopes that ended | 30 days, and 32 MiB for each device that sent them and 128 MiB for an account |
| A document | 16,384 bytes |
| A list | 32 devices at once |
| A word | 65,532 bytes |
| A page of a chat | 50 items |
| Entries and works in a view | 50 each |
| A browser not used | 30 days |
| A reader token | 30 days |
| One read with a reader token | 5 envelopes, 262,144 characters of them as sent |
| Reads with a reader token | 30 a minute for each device |

A document over its limit is refused with `size`.

## 13. Security considerations

- **The relay** can delay and drop, and can see who sends to whom, when, in which class and about how much. From a `latest` envelope of a host it can tell that something is to be deleted, and when. It cannot read, change, repeat or invent. A dropped `kept` is seen as a missing number, except the last one with nothing after it. A removal that is hidden together with every later envelope of the devices that know of it is not noticed. What helps is the switch at the host.
- **A stolen reader token** shows its holder the sealed envelopes that wait for one phone: how many, about how large and when, and in their heads the account and the devices. It opens none of them and changes nothing.
- **Base mode says nothing of the sender.** The identity signature does. The sender's ID is in HPKE's `info`, so a device cannot sign another's ciphertext as its own and have it open.
- **Forward secrecy is by weeks.** Whoever takes a device's private receiving keys opens what was sealed to it in about the last two weeks. For a device that was off it is longer: what was sealed to its last key all that time, until it changes the key and 8 days are over.
- **The numbers of Section 6.4** give something in between one guess in a million on each side, because each side is bound to its offer before it sees the other's.
- **A passkey proves less than a phone's key.** The system's window names the site and not the message. A page that was hostile as the browser was approved may have given a key of its own.
- **A page's code comes from a server**, so a browser is served less (Section 10.7) and approves no device.
