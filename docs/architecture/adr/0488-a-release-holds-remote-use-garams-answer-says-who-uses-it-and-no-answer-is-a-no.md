# ADR 0488: A release holds remote use, garam's answer says who uses it, and no answer is a no

> Status: accepted; supersedes in part
> [ADR-0447](./0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md)
> (§Order of the work, the one sentence "The switch is not in a released
> app")
>
> Superseded in part by
> [ADR-0515](./0515-a-mac-turns-remote-use-on-too-asking-by-touch-id-or-its-login-password.md)
> (§Decision: a Mac turns remote use on too)
> Date: 2027-01-01

## Context

ADR-0447 kept remote use out of every released app while it was built,
and only a build made with a Go tag started it. garam now opens it to
accounts one by one and answers 404 for every other. An account it
opens it to has no released app that holds it.

## Decision

1. **A release holds remote use.** There is no build switch.
2. **garam's answer says who uses it.** The app asks where the account's
   list of devices stands. Until garam answers that, the app shows
   nothing of remote use and opens no connection for it.
3. **No answer is a no.** A refusal, and no answer at all, close it. A
   PC that has remote use on for who is signed in still shows its screen
   and its off switch, so that they can turn it off.

The app turns remote use on on Linux alone: polkit is the one way it has
to ask for the person's password. It cannot be turned on on a Mac or on
Windows.

The rest of ADR-0447 stands. Opening it to accounts other than our own
waits until the owner has decided on ADR-0447's outside review.

## Consequences

- Every released Linux app holds the code, and what keeps a person from
  it is garam's answer.
- A person whose PC cannot reach garam, and has remote use off, sees
  nothing of it until garam answers again.
- A signed-in app asks garam that question also while remote use is off.

## Signs the decision was wrong

- An account garam did not open it to sees anything of it, or its app
  opens a connection for it.
- People it is open to lose its screens often, while garam is reachable.

## Rejected alternatives

- **A build of its own for the accounts it is open to.** It is a second
  release to make, sign and update, for the same code.
- **A list of accounts in the app.** Opening an account would wait for a
  release, and a released app could not be closed.
