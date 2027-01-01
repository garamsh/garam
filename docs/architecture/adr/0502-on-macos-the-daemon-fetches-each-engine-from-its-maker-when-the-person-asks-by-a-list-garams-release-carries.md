# ADR 0502: On macOS the daemon fetches each engine from its maker when the person asks, by a list garam's release carries

> Status: accepted, not built; supersedes in part, on macOS,
> [ADR-0477](./0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md)
> (decision 5, that the engines are fetched by the daemon as on Linux)
> Date: 2027-01-01

## Context

On macOS a bot works inside garam's Linux (ADR-0477), which holds no
Claude Code, Codex or opencode. ADR-0477 decision 5 has the daemon fetch
the engines as on Linux, but on Linux the daemon fetches none: the
person installs each engine with its maker's own command. Nobody types a
command into garam's Linux.

An engine is its maker's. garam has no grant to hand one on, and Claude
Code's terms give none.

The alternatives were to put the engines in garam's system, its program
disk or its packages; to run the maker's installer inside the Linux; or
to have the daemon fetch the maker's published files by a list of their
digests.

## Decision

The daemon fetches an engine's files, unchanged, from its maker's address
when the person asks for it in the app, and runs nothing of them that
does not match the list garam-bot was built with.

1. **No file of an engine is in anything garam publishes**: not the
   system, the program disk, a package, a CI cache or an artifact.
2. **The list** names each engine's version, maker, licence and terms,
   and for x86-64 and arm64 each file with its address, size and digest
   (`bot/internal/engines/engines.json`). It is built into `garam-bot`
   and has no signature of its own: it is as trusted as the program. A
   new version of an engine comes with a new release of garam. An engine
   may be several files.
3. **Nothing is fetched until the person asks.** An engine the person has
   asked for once is moved to the version a later release lists without
   asking again; one never asked for is not fetched. Where the new
   version cannot be had, the one on the disk runs on.
4. **Where the list's digests come from** is the maker's own signature or
   checksum where there is one, checked by the tool that writes the list
   (`bot/cmd/engine-list`), which CI runs again on every change to it:
   - Claude Code: the release manifests Anthropic signs, by the key of
     the fingerprint it publishes,
     `31DD DE24 DDFA B679 F42D 7BD2 BAA9 29FF 1A7E CACE`.
   - opencode: its maker signs nothing, and the version listed publishes
     no checksum. The digest is the one GitHub computed of the release's
     file, and a release's `SHA256SUMS` is compared where it has one.
5. **The engines are on the work's disk,** in a folder of the daemon's,
   `<engine>/<version>-<short digest of its files>/`, so that files that
   change under one version are put beside those a bot is running. A
   folder is written to the disk and then renamed into place whole. The
   version shown is the maker's alone. A bot's sandbox is shown what the
   engine needs to run, read-only.
6. **An engine does not update itself,** and no way of signing in to one
   is removed or blocked.
7. **Codex follows** in the same list: codex-acp is a JavaScript program,
   so its packages are listed one by one at the versions and digests its
   lockfile names, with Node from nodejs.org by the checksums its release
   keys sign. No package manager and no install script runs, and Node is
   in Codex's folder alone, on no bot's `PATH`.

8. **No bot's isolation is off where engines are fetched.** A bot with
   no sandbox could rewrite the engines the others run, so such a daemon
   refuses the choice, and a bot turned off before does not run and says
   why.

A Linux PC is unchanged: the daemon is given no folder of engines and
fetches nothing.

## Consequences

- A person on a Mac gets an engine without a terminal, and from its
  maker.
- An engine's new version, and a fix of it, waits for a release of
  garam.
- A maker that moves or removes a published file stops new downloads of
  that version until a release lists another.
- opencode's digest says the file is the one uploaded to its release, and
  not that its maker made it.

## Signs the decision was wrong

- Releases of garam are cut for an engine's version and nothing else.
- A maker removes listed versions while releases that list them are in
  use.
- A maker publishes a way to sign or verify that the list does not use,
  or asks that its engine not be fetched this way.

## Errata

- **2027-01-01, decision 7.** It expected codex-acp's dependencies to be
  fetched as packages of their own. The published codex-acp carries them
  inside its one package, so the list names for Codex's engine Codex,
  `codex-code-mode-host`, codex-acp and Node. Codex runs most models'
  tools in the second, which it looks for beside itself and whose
  release file is its own. Its dependency `@openai/codex`, npm's copy of Codex, is
  not fetched: codex-acp is told where the listed Codex is (`CODEX_PATH`)
  and does not start without being told.
- **2027-01-01, decision 4.** Two signatures exist that the decision does
  not name. The npm registry signs each package's name, version and
  SHA-512 with its own key, and the tool that writes the list checks it
  for codex-acp against that key, kept in the tool. OpenAI publishes a
  sigstore signature beside each of Codex's release files, which the tool
  does not check: verifying one needs sigstore's libraries, a large set
  of dependencies for this module. Codex's digests are the ones GitHub
  computed of the uploads.
