# ADR 0426: A web page opens a seat request in the desktop app by a garam address that only moves the screen, and the app is one to a login session

> Status: accepted
> Date: 2026-12-26

## Context

A member answers a seat request in the desktop app's Inbox (ADR-0394),
and the web has to be able to bring them there. A scheme of the app's
own is how a page on Linux opens an installed app. Any page can open
such an address, so what it carries is an attacker's to choose. The
system starts a new process for each one, and a second app beside the
first would open the PC's hub twice.

## Decision

1. The address is `garam://inbox/seat/<organization>/<request id>`. The
   packages' desktop entry takes `x-scheme-handler/garam`.
2. An address only moves the screen: it answers nothing and takes no
   other step.
3. The app takes a launch with exactly one argument of that shape, both
   identifiers bounded. Any other argument does nothing.
4. The two values are only matched against what the Inbox read from
   garam. They are put in no request, command or log. One that names no
   request the account reads leaves the Inbox as it is.
5. On Linux the app is one to a login session: a later launch hands its
   command line to the running app over the session bus and ends before
   it opens the hub or the keyring. What arrives over the bus is read as
   any other command line. A session with no bus has no such limit.

## Consequences

- Starting the app again raises the running one.
- Another process of the session can send what a launch can, and can
  therefore raise the window and move it to the Inbox, and no more.
- Another scheme path needs a decision of its own.
- macOS and Windows register no address.

## Options considered

- **An address that accepts or declines.** Any page could then answer for
  the member.
- **A port on the loopback the page calls.** It would answer every page's
  requests while the app runs, and could not start it.
- **A second app for each address.** Two processes would write one hub.
