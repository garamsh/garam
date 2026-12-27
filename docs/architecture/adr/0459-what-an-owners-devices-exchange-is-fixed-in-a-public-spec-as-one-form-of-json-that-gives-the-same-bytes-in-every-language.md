# ADR 0459: What an owner's devices exchange is fixed in a public spec, as one form of JSON that gives the same bytes in every language

> Status: accepted, built in part (the format in `lib/remote/`);
> supersedes in part
> [ADR-0447](./0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md)
> (§3.2 on the form of `info`, §4.3 on two kinds) and
> [ADR-0457](./0457-an-approved-browser-talks-with-the-bots-of-the-owners-pc-and-a-bot-without-isolation-is-used-and-known-only-at-its-pc.md)
> (decision 19: the word to delete is a `kept` envelope)
> Date: 2026-12-27

## Context

- ADR-0447 and ADR-0457 say what the devices exchange and leave the
  bytes to the first pull request. Go, Dart, Swift, Kotlin and
  TypeScript have to write and read them.
- The bytes cannot change after a release, since a device that is off
  still has the old ones.

## Decision

1. **The format is a public spec, `specs/remote-devices/`.** It rules
   over the code, with a JSON Schema of every word. `lib/remote`, the
   server and each app follow it.
2. **What is signed or hashed is JSON in one form:** RFC 8785 with
   integers alone. The signature is over the bytes as they were sent. A
   reader writes the document again and refuses it where the bytes
   differ, so a repeated member, white space or an unknown member never
   passes.
3. **A signature is `r` and `s` as 64 bytes.** WebCrypto and CryptoKit
   give that. Go, Android and a PC's keyring convert from ASN.1.
4. **A device's ID is the hash of its identity key.** So garam cannot
   give one device's ID to another key. Every approval takes new keys,
   and a device that lost its counters comes back as a new one, whose
   numbers start at 1.
5. **There is a third class of envelope, `latest`,** beside `kept` and
   `live`. garam holds the newest of each sender and recipient, and a
   gap in its numbers means nothing. The word to delete and a browser's
   `opened` are of it. As `kept` ones, the number of each replaced word
   would be missing at the recipient and hold up what follows. garam
   learns nothing new: it had to know which one to replace.
6. **A receipt needs no receipt.** Every word says up to which `kept`
   number all has arrived, and which is the oldest its sender still
   keeps. The first lets the other side forget. The second tells a
   number that ended from one that is missing, also once garam deleted
   the head after 30 days.
7. **A device tells garam which session it is by a signed claim** that
   names the session. garam can then end the right session on a removal,
   and a session of the same person that is no device takes no envelope
   off the queue.
8. **The device that seals takes the first suite of the recipient's
   signed entry that it has.** A PC names 1 and 2, a phone 1 and a
   browser 2.

9. **A `kept` word that was opened uses its number, also where it is
   refused.** Else one word that an older app does not know would hold
   up every later one until its end.
10. **The list is judged by its chain alone.** A browser's leaving and
    its 30 days without use end what a host does for it and leave the
    list as it is, so all devices have the same list.
11. **The word to delete holds up to the time it was sealed.** What was
    sealed before is passed over when it comes later, and what was
    sealed after stays. So the time a device writes rises with each
    envelope to the same recipient.

ADR-0447's table of what garam can see grows by one line: the kind of
an envelope is `kept`, `live` or `latest`, so garam can tell that a host
has something deleted at a device and when, and not what.

## Alternatives

- **A binary form with lengths, or CBOR.** Smaller, and as strict.
  Neither is in the standard library of any of the five languages in a
  deterministic form, so each app would carry a parser of ours.
- **JOSE (JWS, JWE).** Its header names the algorithm, which each reader
  would have to pin, and JWE has no HPKE in a finished standard that
  the platforms' libraries carry.
- **Signing whatever bytes were sent, with no fixed form.** Enough for
  the signature. But a list entry has to hold the object that both
  sides checked in the approval, and two languages have to come to the
  same HPKE `info`.
- **Two numbers for the word to delete, in `kept`.** Each replaced word
  would need a second one that says its number is gone.

## Consequences

- The head's `info` is written again from the head, not cut out of it,
  so a wrong writer in one language opens nothing. The vectors find it.
- An app that meets a member it does not know in a signed document
  refuses it. Adding one is version 2. A new word or a member of a word
  is not.
- The schema is what the phone app's stand-in for a host is made from.

## Signs the decision was wrong

- An app needs a JSON writer of its own that is hard to keep right.
- `latest` is wanted for more than one thing between the same two
  devices.
