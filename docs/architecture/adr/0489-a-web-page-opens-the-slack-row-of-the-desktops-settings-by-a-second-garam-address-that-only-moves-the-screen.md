# ADR 0489: A web page opens the Slack row of the desktop's Settings by a second garam address that only moves the screen

> Status: accepted; amends
> [ADR-0426](./0426-a-web-page-opens-a-seat-request-in-the-desktop-app-by-a-garam-address-that-only-moves-the-screen-and-the-app-is-one-to-a-session-bus.md)
> (decisions 1 and 2, which have one address)
> Date: 2027-01-01

## Context

Who calls a bot in Slack and has not linked their account is told so by
garam there, and where to link it (ADR-0485 decisions 5 and 15). A
member who uses the app links it from Settings, Connectors. ADR-0426
gives the app one address, a seat request's, and says that another needs
a decision of its own.

## Decision

1. The app takes `garam://settings/slack/<organization>` too. The
   organization's identifier is held to ADR-0426's shape and length, and
   any other address still does nothing.
2. It opens Settings, Connectors, at the row of the person's own Slack
   account in that organization, where they are in it and it connected
   Slack. Of another organization it opens Connectors alone.
3. It begins no link, ends none and opens no browser: the person
   presses. It waits and is dropped as ADR-0426 decision 2 has it.
4. What garam writes in Slack holds no such address. Slack opens web
   addresses, so the sentence leads to a page of garam's, and that page
   offers the app.

## Consequences

- A page can move an app to Connectors, which holds nothing that is
  pressed by being shown.
- garam-server writes the sentence and its page with the calls from
  Slack (garam-server ADR-0478).

## Rejected alternatives

- **An address that begins the link.** Any page could then open Slack's
  sign-in in front of a member who asked for nothing.
- **One address that names any screen.** Each screen would have to be
  safe to be moved to by anybody, and nobody would decide it.
