# ADR 0515: A Mac turns remote use on too, asking by Touch ID or its login password

> Status: accepted; supersedes in part
> [ADR-0488](./0488-a-release-holds-remote-use-garams-answer-says-who-uses-it-and-no-answer-is-a-no.md)
> (§Decision, the paragraph "The app turns remote use on on Linux
> alone")
> Date: 2027-01-02

## Context

ADR-0488 turned remote use on on Linux alone, because polkit was the one
way the app had to ask for the person's password. A Mac runs bots in
garam's Linux, and its owner wants to carry on with them from a phone.
macOS has LocalAuthentication, which asks for Touch ID or the login
password.

## Decision

1. **A Mac turns remote use on as a Linux PC does.** Windows does not:
   the app has no way to ask there.
2. **Each step that asked on Linux asks through LocalAuthentication**,
   by the policy that takes Touch ID or the Mac's login password. No
   earlier unlock is reused, one question is shown at a time, and the
   question says what the step does. An answer that does not confirm, a
   question that cannot be shown and an app run as the administrator
   refuse the step.
3. **A Mac that holds no bot connects all the same** and tells its
   devices of none: one that cannot hold garam's Linux, and one where it
   is not set up. Where the Linux is set up and does not answer, nothing
   is told or withdrawn until it does.
4. **Removing all of the bots' things from a Mac keeps its keys for
   remote use.** They are the app's, not a bot's.

The rest of ADR-0488 stands.

## Consequences

- The devices learn of the bots of a Mac after it is set up, at the
  latest the next time the Mac looks which bots they may know of.
- After all of the bots' things are removed, the devices drop what they
  held of those bots, and the Mac stays in the account's list.
- On a Mac with a login password and no Touch ID, the password is what
  is asked.

## Signs the decision was wrong

- A step of remote use goes through on a Mac without the person
  answering for that step.
- A device of the owner is told of a bot on a Mac that holds none, or
  loses bots of a Mac whose Linux is only starting.

## Rejected alternatives

- **Biometrics alone.** A Mac without Touch ID could not turn it on.
- **Deleting the keys with the bots' things.** The person would have to
  connect every device again to take back what was never a bot's.
