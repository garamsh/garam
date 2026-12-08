# The `garam` package

The one install for a PC that runs bots (ADR-0217): `make package` at
the repository root builds a `.deb`, an `.rpm` and an Arch package
named `garam` that carry the desktop app, garam's host connector and
garam-bot's daemon together. The three separate packages
(`garam-desktop`, `garam-connector`, `garam-bot-daemon`) stay for
headless installs and conflict with it.

## Build

- `make package` writes the three into `packaging/out/dist/`. It builds
  the desktop app (Go, Node and WebKitGTK), the connector's Go binary,
  and garam-bot's daemon from the module `GARAM_BOT_VERSION` pins,
  taking that module's `packaging/` for the daemon's files.
- `make test-package-arch` builds them and installs the Arch package in
  an unprivileged Arch container that runs no systemd, checking the
  files, the accounts, the units and the removal.
- Neither is part of `make ci`: `.github/workflows/ci.yml`'s
  `bundle-package` job runs both on a pull request that selects the app
  or the connector. Nothing uploads what they build.

## Install

- Debian: `sudo apt install ./packaging/out/dist/*.deb`
- Fedora: `sudo dnf install ./packaging/out/dist/*.rpm`
- Arch: `sudo pacman -U ./packaging/out/dist/*.pkg.tar.zst`

It makes the accounts and groups the connector and the daemon need,
adds `garam-bot` to `docker`, admits the connector's account to the
daemon's socket, and enables and starts `garam-bot-daemon.service` and
`garam-connector.service`. A first install needs no `systemctl`
command.

## Still owed

- **The default endpoint's server root is not shipped.** No root for
  `machine.garam.sh` is in this repository, so the bundle cannot carry
  one as `connector.env`'s default; set
  `GARAM_CONNECTOR_SERVER_CA_FILE` as `connector/README.md` §Server
  root says until it can.
- **The workspace images are not shipped as archives.** garam-bot's
  `make local-images` builds them but saves no archive, so a Bot has no
  workspace until `daemon.env` names them
  (garam-bot `docs/operations/daemon-linux.md`); #2248 carries it.

## Uninstall

- Debian: `sudo apt remove garam`, or `apt purge` to drop the env files.
- Fedora: `sudo dnf remove garam`
- Arch: `sudo pacman -R garam`
