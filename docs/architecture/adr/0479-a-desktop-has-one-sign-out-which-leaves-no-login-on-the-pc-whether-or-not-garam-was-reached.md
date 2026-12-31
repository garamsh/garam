# ADR 0479: A desktop has one sign-out, which leaves no login on the PC whether or not garam was reached

> Status: accepted; supersedes in part
> [ADR-0373](./0373-a-personal-bot-is-declared-to-garam-as-it-is-made-and-deleted-with-it-its-switch-is-garams-alone-and-disconnecting-a-device-empties-its-keychain.md)
> (decision 5, and the consequence that sign-out keeps the session where
> garam did not answer)
> Date: 2026-12-28

## Context

The desktop had two ways to leave: "Sign out", which kept the login on
the PC where garam did not answer, and "Disconnect this device", which
did not. A person leaving a PC cannot be expected to know which of the
two words leaves nothing behind.

## Decision

1. **There is one sign-out.** The core asks garam to end the session,
   waiting ten seconds at most, then deletes the tokens and the
   session's device key from this PC whether or not garam answered. The
   apps the gateway was bound for the bots are taken away. A session in a
   keyring that is locked and stays so, that no longer answers, or that
   refuses the deletion is not known to be gone: the sign-out fails, and
   the person tries again. Once the session is gone the person is signed
   out, whatever else could not be deleted; the core deletes that again
   when the app starts and before the next sign-in, and no one is signed
   in while what remote use kept for the account is still there.
2. **The answer says whether garam was reached.** Where it was not, the
   screen says that garam still holds the sign-in, that it can be ended
   from the device list on another device or on the web, and that unused
   it ends by itself after 90 days.
3. **The session's device key is deleted, because nothing is lost with
   it.** Every sign-in makes a new one, and nothing is sealed to it.
4. **What a sign-out and the next sign-in do with the rest:**

   | What | At sign-out |
   | --- | --- |
   | The bots, their chats, memory, files and documents | stay |
   | A bot's registration with an organization, and a personal bot's record at garam | stay |
   | A bot's own sign-in to its engine, and the AI accounts | stay; the app does not touch them |
   | Remote use: this PC's keys and device list, and so the phones connected to it | deleted, as ADR 0447 has a sign-out do; a phone is connected again after the next sign-in. The session's device key has no part in this, so keeping it would keep none of them |
   | The copy a viewer keeps of another PC's chats | deleted (ADR 0447), and fetched again from that PC |
   | Writing of an organization's pages not yet sent | asked about first, then dropped |
   | The apps bound for the bots, and what organizations decided | taken away, and bound and asked again after the next sign-in |

5. **A sign-out stops no bot and no automation.** What needs garam, such
   as a webhook start, an organization's mail or decision, or an app's
   token, does not happen until someone signs in.

## Consequences

- A sign-out with no route to garam leaves the session valid at garam
  until it is ended from elsewhere or lapses.
- Such a sign-out now also deletes what remote use and the gateway held,
  which the former sign-out kept.
- A refresh of the session under way when the ten seconds end is given
  up: its answer would be deleted with the session.

## Signs the decision was wrong

- People sign out with no route to garam in order to sign back in to the
  same session, and lose phones they meant to keep.
- A thing is found to be sealed to the session's device key.

## Rejected alternatives

- **Keep both.** The difference shows only when garam is unreachable,
  which the person does not know when choosing.
- **Keep the login where garam did not answer.** A person who asked to
  leave a PC would leave their login on it.
