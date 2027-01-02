# ADR 0509: On Windows the app starts the holder, has it start at sign-in by the account's Run key, and removes only the distributions it can tell garam made

> Status: accepted, not built (no release carries the holder);
> supersedes in part, on Windows,
> [ADR-0477](./0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md)
> (decision 5, that the engines are fetched by the daemon as on Linux)
> Date: 2027-01-02

## Context

ADR-0477 decision 27 has garam's Linux held on Windows by a process
without a window that starts at sign-in, and part 8 makes the app a
package, whose start at sign-in is Windows's `StartupTask`. Until then
the app is no package. A PC may hold distributions that have garam's
names and that garam did not make.

[ADR-0502](./0502-on-macos-the-daemon-fetches-each-engine-from-its-maker-when-the-person-asks-by-a-list-garams-release-carries.md)
says how an engine comes to the Linux of a Mac, and
[ADR-0507](./0507-on-windows-garams-programs-run-from-the-releases-verified-image-which-the-app-puts-into-the-distribution.md)
left a Windows PC's open.

## Decision

1. **The holder lies beside the app's program** and the app starts it as
   a process of its own, which goes on after the app. An app without it
   beside it offers no bots on the PC.
2. **It starts at sign-in by a value of the account's `Run` key,** which
   asks no administrator. What the person turned off in Task Manager or
   in Settings is read from `StartupApproved\Run`, is shown as off and
   is not turned on again by the app. The package of part 8 registers
   the same thing by `StartupTask`.
3. **Removing all of it unregisters the distributions that garam made,**
   as their mark says. One that only has such a name is left, and the
   log names it. One whose mark cannot be read is left, and the removal
   fails and says so: it may hold the work. So it does while a disk that
   an unregistering left is there. One too broken to start is removed at
   the person's word alone, as ADR-0477 part 6 has it; the screen that
   asks for that word is not built, and a removal that meets such a one
   does not end without it.
4. **An engine comes to a Windows PC's Linux as to a Mac's** (ADR-0502):
   the units are the same, and the daemon fetches from its maker, by the
   x86-64 list it is built with, what the person asks for.

## Consequences

- A PC has one way to get an engine on both systems.
- A distribution that garam cannot read stays on the disk until the
  person removes it.

## Signs the decision was wrong

- Windows changes what `StartupApproved` holds, and a start the person
  turned off is shown as on.
- People are left with distributions they cannot tell how to remove.

## Rejected alternatives

- **A scheduled task or a service** for the start at sign-in: a service
  asks an administrator, and neither shows among the startup apps where
  a person looks to turn one off.
- **Removing every distribution of garam's names:** a name says nothing
  of who made it.
