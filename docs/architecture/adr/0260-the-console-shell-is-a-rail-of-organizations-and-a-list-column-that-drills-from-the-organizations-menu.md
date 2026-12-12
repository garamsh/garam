# ADR 0260: The console shell is a rail of organizations and a list column that drills from the organization's menu

> Status: accepted
> Date: 2026-12-13

Drafted for #2809, which Part of #2460 and the owner's mockup 8 specify
(`~/Documents/garam-frontend/2026-12-13-mockup-8/`, decisions 1 to 11).
The number is reserved by no issue: 0259 belongs to #2811, so 0260 is the next free one.
It supersedes [ADR-0224](./0224-the-console-sidebar-is-chat-documents-and-bots-and-settings-holds-the-rest.md)
in part, in one place: the sidebar of the console's shell.

## Context

- **What the owner decided** (mockup 8, #2460). A personal space and an
  organization's space are apart, and an organization's is where work is
  done rather than where it is administered. One left bar replaces the
  switcher-and-sidebar: a 64 pixel rail, then a list column that opens on
  the organization's menu and drills into the entry chosen. Settings is
  shown only on request, and its name for an organization is Admin, with
  a shield.
- **What ADR-0224 built.** A resizable sidebar holding the organization
  switcher, a reorderable menu, starred bots and one Settings list for
  everything else.

## Decision

1. **The rail is 64 pixels wide** and holds the garam mark, one badge per
   organization of the caller with the current one marked, the way to
   join or create another, and at its foot the account menu (theme,
   language, Sessions, Sign out). An organization the API did not list
   leaves the badges out and keeps the account menu.
2. **The list column opens on the organization's menu:** Bots, People
   and, for an owner or admin, Admin. An entry is left out where the
   server denies the caller every list under it, by the one permission
   check the organization's layout already makes. Opening an entry
   replaces the column with that entry's lists under a row "‹ name"
   that returns to the menu, and the entry's creating action at the row's
   end. Which entry a section belongs to is read from the pathname; the
   routes do not change.
3. **Admin holds the sections that administer:** Groups, Projects,
   Places, Apps, Permissions, App access, Access log and Settings.
   Members is People's. The sections' routes stand.
4. **The column belongs to an organization's pages.** Outside one (the
   organizations list, Sessions, an invitation) and inside one the
   caller does not hold, there is none. Below 768 pixels it is a sheet
   behind a button in the top bar.
5. **The top bar stays,** with the breadcrumb and the command palette:
   an entry's page has no other way back to its list and the palette is
   the console's only search.
6. **The menu is not arranged by the reader,** and stars are gone. The
   arrangement and the stars lived in the browser alone and their only
   reader was the sidebar; the column's menu is three entries.
7. **Every word is from the catalogue** (ADR-0256), `shell.*`.

## Consequences

- **Chat, Documents, Products and the Store are not entries.** The
  platform has no API for any of them, so no screen can show real data;
  an entry is added with the API that fills it.
- **The Settings page's own navigation is gone;** Admin's list replaces
  it.
- **The resizable, collapsible sidebar and its cookies are gone.**

## Signs the decision was wrong

- **People look for Members under Admin.** It belongs in both.
- **Administrators keep opening one Admin list.** It belongs in the
  menu.

## Declined

- **Keep the sidebar and add the rail.** Two navigations over one
  console, the second duplicating the first.
