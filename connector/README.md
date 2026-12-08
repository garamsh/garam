# Host connector on Linux

How to build, install, start and remove the host connector's package,
`garam-connector`, on a computer that runs `garam-bot daemon`.

The packages are installed from the machine that built them. Nothing
uploads or publishes them.

## Build

- `make -C connector package` writes a `.deb`, an `.rpm` and an Arch
  package to `connector/packaging/out/`, for the architecture Go builds
  for.
- `make -C connector test-packages` builds them and installs the `.deb`
  and the `.rpm` in a Debian and a Fedora container booted with systemd.
  It needs Docker, runs privileged containers and installs no daemon.
- `make -C connector test-package-arch` installs the Arch package in an
  unprivileged container that runs no systemd and checks the files, the
  account and the unit, without starting the service.

## Install

1. Build and install the daemon's package, `garam-bot-daemon`, as
   garam-bot's `docs/operations/daemon-linux.md` describes at the
   commit it is built from.
2. Install this package:
   - Debian: `sudo apt install ./connector/packaging/out/*.deb`
   - Fedora: `sudo dnf install ./connector/packaging/out/*.rpm`
   - Arch: `sudo pacman -U ./connector/packaging/out/*.pkg.tar.zst`

It makes the account `garam-connector` and adds it to the daemon's
socket group, `garam-bot-users`. The unit's settings are in
`/etc/garam/connector.env`, which an upgrade keeps when edited.

## Server root

`machine.garam.sh` presents a certificate that chains to garam's own
server root, not to a system root, and no package carries that root.

1. Get the root, a PEM certificate, from whoever runs the deployment:
   it is the file `GARAM_MACHINE_SERVER_ROOT_FILE` names there.
2. Put it in place:
   `sudo install -m 0644 <file> /etc/garam/server-root.crt`
3. Remove the `#` before `GARAM_CONNECTOR_SERVER_CA_FILE` in
   `/etc/garam/connector.env`.

## Start order

1. `sudo systemctl enable --now garam-bot-daemon`
2. `sudo systemctl restart garam-bot-daemon`. The daemon reads the
   members of `garam-bot-users` at its start and admits them by uid,
   so a daemon that was already running when this package was
   installed refuses the connector until it is restarted.
3. `sudo systemctl enable --now garam-connector`
4. `journalctl -u garam-connector` shows what it does. It registers
   once the daemon holds a registration token for garam.

## Uninstall

- Debian: `sudo apt remove garam-connector`, or `apt purge` to drop
  `/etc/garam/connector.env` as well.
- Fedora: `sudo dnf remove garam-connector`
- Arch: `sudo pacman -R garam-connector`

Removal stops and disables the service and keeps the account, its
group memberships, `/etc/garam/server-root.crt` and the connector's key
and record. To forget this computer's identity as well:

- `sudo rm -r /var/lib/garam-connector`
- Drop the daemon's `garam` binding, so the desktop app stops showing
  this computer as connected, from an account the daemon admits
  (`garam-bot-users`):
  `curl --unix-socket /run/garam-bot-daemon/api.sock -X DELETE http://localhost/daemon/v1alpha1/bindings/garam`
  The daemon refuses it while an object of the connector's is still
  there (BIND-4), so remove those first, as
  `docs/architecture/clusters.md` says.
- `sudo userdel garam-connector`
- `sudo systemctl restart garam-bot-daemon`
