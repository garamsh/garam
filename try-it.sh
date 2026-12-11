#!/bin/sh
# Try garam's bots on this PC. Run it from the root of a garam checkout on dev.
# Nothing is installed. Closing the app stops the daemon and removes the temp folders.
set -eu
umask 077
T=$(mkdir -p /var/tmp/garam && mktemp -d -p /var/tmp/garam tryit.XXXXXX)
R=$(mktemp -d /tmp/gt.XXXXXX) # short on purpose: WebKit does not start under a long one
D=
trap '[ -n "$D" ] && kill $D 2>/dev/null; sleep 2; chmod -R u+w "$T" 2>/dev/null; rm -rf "$T" "$R"' EXIT
trap 'exit 130' INT TERM
mkdir "$T/tmp" "$T/claude" "$T/state" "$T/decl" "$T/bind" "$T/host" "$T/run" "$T/sb" "$T/tools" "$T/home" "$T/data" "$T/config"
heavy() { TMPDIR=$T/tmp "$HOME/.config/systemd/user/heavy-run.sh" garam 8 -- "$@"; }

(cd bot && heavy go build -o "$T/garam-bot" ./cmd/garam-bot && heavy go build -o "$T/claude/claude-adapter" ./cmd/claude-adapter)
(cd garam-desktop/frontend && heavy pnpm install --frozen-lockfile && heavy pnpm build && touch dist/.gitkeep)
(cd garam-desktop && heavy go build -tags production -o "$T/garam-desktop" ./cmd/garam-desktop)

# The sandbox hides /home, so a Claude Code installed there is copied out.
cp "$(readlink -f "$(command -v claude)")" "$T/claude/claude"
printf '#!/bin/sh\nPATH=%s:$PATH exec %s/claude-adapter "$@"\n' "$T/claude" "$T/claude" >"$T/claude/adapter.sh"
chmod 700 "$T/claude/claude" "$T/claude/adapter.sh"

env -i HOME="$T/home" USER="$USER" PATH="$T/claude:/usr/local/bin:/usr/bin" XDG_RUNTIME_DIR="$R" \
  "$T/garam-bot" daemon \
  --api-socket="$T/run/api.sock" --state-dir="$T/state" --declarations-dir="$T/decl" --bindings-dir="$T/bind" \
  --host-dir="$T/host" --user-login-dir=/var/tmp/garam/e2e-login --login-uid="$(id -u)" --login-claude="$T/claude/claude" \
  --sandbox-entrypoint="$T/claude/adapter.sh" --sandbox-read-only="$T/claude" --sandbox-runtime-dir="$T/sb" \
  --tool-socket-dir="$T/tools" --workspace-network >"$T/daemon.log" 2>&1 &
D=$!
sleep 8
curl -s --unix-socket "$T/run/api.sock" http://localhost/daemon/v1alpha1/logins/claude-code
echo

WAYLAND_DISPLAY="${XDG_RUNTIME_DIR}/${WAYLAND_DISPLAY:-wayland-1}" XDG_RUNTIME_DIR="$R" XDG_DATA_HOME="$T/data" \
  XDG_CONFIG_HOME="$T/config" GARAM_BOT_DAEMON_SOCKET="$T/run/api.sock" "$T/garam-desktop"
