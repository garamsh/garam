# ADR 0512: The phone opens linking only where the person asks for it, and its app lock is off until turned on

> Status: accepted, built; supersedes decision 24 of
> [ADR-0457](./0457-an-approved-browser-talks-with-the-bots-of-the-owners-pc-and-a-bot-without-isolation-is-used-and-known-only-at-its-pc.md)
> in part (the lock on from the first start, and asking only as it is
> turned off)
> Date: 2027-01-02

## Context

A person who had just signed in on a phone met a linking screen that had
opened by itself, before they had seen what the app holds without a PC:
the Inbox, the tasks and Cowork, which are garam's. The app lock, on from
the first start, asked for their face each time the app opened, which the
owner did not want unless they had chosen it.

The app lock is a gate over the screens (`LockGate`). The keys of the
phone ask for the person themselves, by what the system holds them under,
and read nothing of the lock's setting, so the lock's default changes
nothing about what a key takes to be used.

## Decision

1. **No linking screen opens by itself.** Signing in shows Home. Where no
   PC is to be seen, Home and Chat say why one is connected and have one
   button for it. The press opens the linking screen where the phone is
   in no list or its approval key is gone, and the screen that adds a PC
   where it is listed. Where garam offers the account no use of a PC, or
   does not answer, the press says so and opens nothing.
2. **What only the opening screen told is said where the button is**: an
   approval key that is gone, and a new list garam was not heard to take.
3. **The app lock is off until the person turns it on** in the settings.
   Turning it on and turning it off each ask for the person once. No
   stored setting means off.
4. **The rest of decision 24 stands.** A phone without a screen lock
   cannot be approved and shows no chat, lock on or off. A lock that
   cannot be read stays locked. What the system asks of the person before
   a key is used, and the sign-in asked again before a list is replaced
   or an account deleted, do not depend on the lock.

## Consequences

- With the lock off, which is how a phone starts, whoever holds the
  unlocked phone reads what the app shows, and Android keeps a picture of
  the app in its list of recent apps, except of the screens that make an
  account, take a password or a code and confirm an age.
- A PC is connected only by a person who looks for it. The button is on
  the two screens where a PC's bots would be.

## Alternatives considered

- **Ask at the first start whether to lock.** One more screen before the
  person sees anything, for a setting they can find where the others are.
- **Lead to linking on a later day.** It moves the surprise and keeps it.
