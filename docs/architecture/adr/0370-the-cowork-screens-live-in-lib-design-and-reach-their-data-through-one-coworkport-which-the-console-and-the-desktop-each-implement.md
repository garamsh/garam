# ADR 0370: The Cowork screens live in lib/design and reach their data through one CoworkPort, which the console and the desktop each implement

> Status: accepted;
> superseded in part by
> [ADR-0476](./0476-the-web-keeps-the-console-alone-of-its-screens-for-work-and-an-organization-is-managed-there-alone.md)
> (decision 2: the console implements no `CoworkPort`; not built)
> Date: 2026-12-21

Drafted for the first bundle of the shared Cowork screens (the editor
core). The number is the PM's reservation. It pairs with decision 8 of
[ADR-0363](./0363-cowork-pages-are-served-by-a-page-family-of-operations-beside-the-deprecated-node-one-and-lib-cowork-holds-the-kinds-checks-and-view-rules.md),
which says how a page is written, and this says where the screens that
write it live.

## Context

- **Two sets of screens for one page.** The console draws Cowork in
  `platform-web/src/app/console/_components/cowork/` and the desktop in
  `garam-desktop/frontend/src/Cowork*.tsx`. They share `lib/design`'s
  tokens and primitives and `lib/platform-sdk-ts`, and nothing of the
  screens. ADR-0363 decision 8 asks both to write a page the same way:
  always editable, a character being composed left alone, commands where
  the caret is. Written twice, the two drift.
- **The prototype is one set of screens.** `proto/cowork-writing` (#3223)
  draws every part of that decision once, on `lib/design`, over a
  browser-only store. What it lacks is a way to put a real source in
  that store's place.
- **The two apps reach their data differently.** The console calls
  `lib/platform-sdk-ts` over HTTP. The desktop calls Wails bindings into
  a Go core, which serves a personal space from its own store and an
  organization's from the platform.

## Decision

1. **The Cowork screens live in `lib/design/src/cowork/`.** One folder
   a part: `editor/` (the line editor, its slash menu and its mark
   bubble), `port/` (the shapes and the port), and the further parts
   of the page shell, collections and bot presence as they move. An app
   imports them as `@garam/design/cowork/<part>/<file>` and draws nothing
   of Cowork itself beyond mounting them.
2. **A screen reaches its data through one `CoworkPort`,** an interface
   in `lib/design/src/cowork/port/port.ts` covering pages, blocks, the
   live document, views, shares and versions, in the page family of
   ADR-0363 decision 1. A screen imports no SDK and no binding. The
   console implements the port over `lib/platform-sdk-ts` and the
   desktop over its Wails bindings, so both answer in the shapes of
   `port/model.ts`.
3. **The words and the identity come in as arguments.** A screen takes
   its words as a function and the person's own ID as a value. Each app
   keeps its messages files, so the language and the sample names of one
   app are not in the other's screen, and `lib/design` holds no message
   catalogue.
4. **What a composing character may change is the editor's, once.** The
   rule of ADR-0363 decision 8, that nothing on the screen changes
   between the start and the end of a composition, is kept by
   `editor/composing.ts`, which every part that redraws on a keystroke
   asks. An app does not keep its own copy.
5. **The shapes are not the wire.** `port/model.ts` is what a screen
   draws. Where `lib/platform-sdk-ts` or `lib/cowork` shapes differ, the
   port's implementation maps them; `lib/cowork` stays the one holder of
   the kinds, checks and view rules (ADR-0363 decision 3).

## Consequences

- A change to how a page is written is made and tested once, in
  `lib/design`, by `make -C lib/design ci`. The console pins
  `lib/design` by commit and the desktop takes it from the workspace, so
  the two draw the same screen from the same code.
- The two apps keep their own tests for their port implementations and
  for mounting the screens, not for the screens.
- The old Cowork screens of both apps go when each mounts these
  (bundles for the console and for the desktop); until then they stay.
