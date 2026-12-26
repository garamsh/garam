# ADR 0426: A web page opens a seat request in the desktop app by a garam address that only moves the screen, and the app is one to a session bus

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
2. An address only moves the screen: it opens the Inbox, answers nothing
   and takes no other step. Any page can send one at any moment, so the
   app is raised and the move waits while it would lose what the person
   is doing: a sign-in, the making of a new bot, the first included, an
   open dialog, a typed field that still holds its text, or the caret in
   an editor. A checkbox or radio button is no typed field. A move that
   has waited 5 minutes is dropped.
3. The app takes a launch with exactly one argument of that shape, both
   identifiers bounded. Any other argument does nothing.
4. The app does not use the two values yet: it opens the Inbox. A later
   change may match them against what the Inbox read from garam. They are
   put in no request, command or log.
5. On Linux the app is one to a session bus. Before anything else a
   launch takes a name on the bus. One that finds it taken hands its
   command line to the app that holds it and ends, having opened neither
   the hub nor the keyring; where that app does not answer within 5
   seconds, the launch says so and ends. What arrives over the bus is
   read as any other command line. A session with no bus, or one whose
   bus refuses the name, has no such limit.
6. The update from inside the app (ADR-0395) has two exceptions, which
   the change that builds it makes. The new version the running app
   starts with the socket of the handover does not take the name at its
   start, and takes it when the old app has ended. An argument that only
   checks the version itself is answered before the name is looked at.
   Without the first every update would end at its start, and without the
   second a check would hand over to the running app and pass unrun.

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
