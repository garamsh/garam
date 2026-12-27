# ADR 0456: The desktop page's files are in folders by subject, one level deep

> Status: accepted
> Date: 2026-12-27

## Context

- `garam-desktop/frontend/src` held about 400 files and no folder. The
  shared screens (`lib/design/src`) and the web console are divided by
  subject.
- The page has no linter. Its checks are the type check, Prettier and
  Vitest.

## Decision

1. **Every file of the page is in a folder named for its subject, one
   level deep**, under the names `lib/design` and the web console use
   where they have one: `core` (what calls the Go core for more than
   one subject), `chat`, `inbox`, `cowork`, `teams`, `orgs`,
   `settings`, `skills`, `auth`, `menu`, `components`, `lib`,
   `testing`, and `bots`, `store` and `computer` (this PC, its daemon
   and the app's updates).
2. **At the bottom of `src/` is only what opens the app**, the words
   every folder draws from, and the tests of the whole app.
3. **A folder's inner files are its own.** Another folder imports only
   what the folder offers it, and no new pair of folders comes to
   import each other. A check holds this and rule 2.

## Alternatives

- **An `index.ts` per folder.** It adds a file to each folder, rewrites
  every crossing import to it, and draws a folder's whole public side
  into whatever imports one name of it.
- **Folders by kind (screens, hooks, types).** A change to one subject
  would touch every folder, and the shared screens and the web console
  are divided by subject.

## Consequences

- A new file has a subject, and its folder says who it is for.
- Some folders import each other today. The move changes no import but
  its path, so the circles stay until the files are changed.

## Signs the decision was wrong

- A change to one subject often touches three folders.
- `core` comes to hold what one subject alone uses.
