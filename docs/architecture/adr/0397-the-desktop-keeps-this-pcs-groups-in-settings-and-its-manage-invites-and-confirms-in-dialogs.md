# ADR 0397: The desktop keeps this PC's groups in Settings, and its Manage invites and confirms in dialogs

> Status: accepted; supersedes in part ADR-0269 (decision 3's groups
> under Admin)
> Date: 2026-12-23

## Context

- ADR-0269 moved the screens of Settings that concern an organization
  under its Admin, the groups among them.
- The groups are not an organization's. The hub holds them on this PC
  under no organization, and every organization chosen shows the same
  ones.
- Beside the web console's teams, a "Groups and leads" row under an
  organization reads as that organization's teams, which it is not.
- The desktop's members were a list of cards with a button for each
  act on each row, and the web console's are a table with a row menu.

## Decision

1. **Settings holds "Groups on this PC", and Manage holds no groups.**
2. **Manage's members are a table** with an avatar, name and role and
   one menu for each row. It lists the organization's people and the
   bots of its teams, narrowed by kind, team and role, and a row's menu
   adds that person or bot to a team. A removal or a handover of
   ownership is confirmed in a dialog.
3. **An invitation is made in a dialog** opened from the members and
   from the overview. Its token is shown there once, and the dialog does
   not close while the call runs. The pending invitations are a table of
   their own under the members.
4. **The members table has no column of check boxes.** The desktop has
   no act on several members at once.

## Consequences

- A person in no organization and a person in several reach the same
  groups in one place.
- A bulk act on members, if one is added, brings the column with it.
