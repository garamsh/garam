# Desktop app

What the Linux desktop app, `garam-desktop/`, is responsible for: the
two paths it reaches the PC and the account by, what it holds, the
releases it requires, and how it is packaged.

Nothing here is built. ADR-0202 decides the shape and #2128 builds
it; the directory, its gate and its entry in `tooling/ci/modules` do
not exist until its second pull request merges.

## Contents
- What it is
- The two paths
- What it holds and what it must not
- The releases it requires
- Packaging
- What it does not decide
- Not established
- Decisions this rests on

## What it is

The person's own PC place, and a client of every place and bot of
their garam account. It is a Wails v3 application: a Go core and the
system's web view, with a TypeScript and React front end that uses
`lib/design/`. Its folder is `garam-desktop/`, a Go module in
`go.work` with the front end as a pnpm package inside it. The engine,
`garam-bot daemon`, stays in garam-bot.

## The two paths

- **The PC's own place:** `garam-desktop/internal/place/`, the client
  of the daemon's local API, interface 12 in garam-bot's `api` module.
  It finds the socket as that specification's T-2 says, reads
  `GET /daemon/versions` first, and reports an unsupported release as
  unsupported, never as a daemon that is down.
- **The whole account:** `garam-desktop/internal/account/`, the client
  of garam's public API through `lib/platform-sdk-go/`, signed in by
  the device grant (ADR-0120) with a session of its own.
- The packages import neither each other nor the other's module, and a
  test fails the build when one does. Registering the PC is the one act
  needing both, and `garam-desktop/internal/registration/` is the one
  place they meet.

## What it holds and what it must not

- It holds the person's session, in
  `~/.config/garam/desktop/credentials`, and nothing of the daemon's
  state beyond the process's memory.
- The page holds no credential and no address: the core holds both.
- It holds no bot's token or connector's key, calls no workspace, bot
  process, model gateway or remote place, and calls no API the console
  and the CLI do not.

## The releases it requires

- Interface 12 `v1alpha1`, at a `SpecRelease` of the same major and
  minor as 0.1. The pin is in `garam-desktop/go.mod`, which is
  authoritative for the garam-bot commit or tag.
- The public API of the garam release the app is tagged with. No
  version of the server is read at run time.

## Packaging

A `.deb`, an `.rpm` and an AppImage, built on a `v*` tag. The first
two depend on the daemon's package and on garam's connector's package.
Updates come from the package source or the AppImage's update
information. Flatpak, Snap and macOS are not built.

## What it does not decide

The screens, layout and styling are the Designer's. The daemon's
behaviour, local API and Linux package are garam-bot's. What the
account's places and bots are is the platform's.

## Not established

- **Everything above is unbuilt** (#2128).
- **Where the `.deb` and `.rpm` repository is hosted,** so how an
  installed app is updated.
- **How the app reads a server's release,** which no endpoint answers.
- **That Wails v3 builds on the CI runner and on the distributions'
  WebKitGTK,** which the second pull request measures.

## Decisions this rests on

- [ADR-0202](./adr/0202-the-desktop-app-is-a-wails-application-in-garam-desktop-with-a-go-core-and-two-clients-that-never-meet.md)
  — the toolkit, the folder, the two paths, what the app must not
  hold, the releases it requires and the Linux packages
- [ADR-0120](./adr/0120-a-person-signs-the-cli-in-by-the-device-grant-and-holds-a-server-side-session-as-a-bearer.md)
  — the device grant and the session the app signs in with
- [ADR-0132](./adr/0132-a-root-folder-is-an-executable-unit-named-service-surface-and-code-libraries-sit-under-lib.md)
  — the folder is named `<service>-<surface>`
