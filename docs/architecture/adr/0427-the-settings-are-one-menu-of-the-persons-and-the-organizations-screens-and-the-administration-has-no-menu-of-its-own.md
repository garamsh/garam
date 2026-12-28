# ADR 0427: The settings are one menu of the person's and the organization's screens, and the administration has no menu of its own

> Status: accepted; supersedes in part ADR-0269 (an organization's
> screens under its Admin) and ADR-0397 (the groups' place, Manage's
> members and invitations);
> superseded in part by
> [ADR-0476](./0476-the-web-keeps-the-console-alone-of-its-screens-for-work-and-an-organization-is-managed-there-alone.md)
> (decisions 1 to 3 and 6: the settings hold no screen of an
> organization; not built)
> Date: 2026-12-26

## Context

- The person's choices were in Settings and the organization's in
  Manage, two places of different shapes, with an overview that only
  led to the other screens.
- The web and the app drew the same screens twice.
- ADR-0423 let a screen put its own menu in the column's place.

## Decision

1. **Settings is the menu entered.** It holds two groups: the person's
   screens (profile, AI accounts, notifications, look and language,
   connectors, this computer) and the chosen organization's (general,
   products, members, permissions, access log, connectors). Looking
   through it finds a screen or a row by name.
2. **A member sees the organization's products alone.** A role that
   was not read hides no screen; the organization refuses what the
   person may not do.
3. **There is no overview.** What waits on the products' boards is
   counted on the settings row, which then opens the products.
4. **A screen is one shape**: named boxes of rows, drawn by
   `lib/design/src/settings`, which the web draws too. An app draws no
   row it has no call for.
5. **This computer holds what is this PC's**: updates, the daemon,
   developer mode, the workspace, automations, the hub's bot-to-bot
   limits and the groups.
6. **Members lists people.** A bot is the Teams screen's.
7. **Manage goes.** The requests of bots to register are answered in
   the Inbox's notifications, where an organization's home leads.

## Consequences

- A screen of the organization is found beside the person's, and the
  two do not differ in shape.
- The web and the app change together where a screen changes.
- What the app has no call for (renaming and deleting the
  organization, mail to every member, policies, projects) is the web's
  alone until the app has one.
