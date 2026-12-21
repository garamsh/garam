# Screen targets

How a bot works a browser, a phone or a desktop: the `screen` tools,
the targets behind them, who watches and stops them, and what each
placement needs.

**None of this is built.** It is the direction
[ADR-0366](./adr/0366-a-bot-works-a-browser-a-phone-or-a-desktop-through-one-versioned-set-of-screen-tools-and-this-desktop-is-a-target-its-owner-turns-on-with-a-visible-stop.md)
took; the first edition is the browser, on the PC and on a cluster.

## Current decisions

- **One MCP server, `screen`, for every target.** Version 1 has six
  base tools every target serves: `screen_open`, `screen_read`,
  `screen_screenshot`, `screen_click`, `screen_type` and
  `screen_scroll`, each taking a `target`, and `screen_targets` lists a
  bot's targets. A target kind adds tools named `<kind>_<verb>`.
- **The version is the server's.** A new tool or optional member is a
  minor change; a removed, renamed or weakened one is a new major,
  served as `screen2` beside `screen` for one release.
- **Structure first.** `screen_read` answers the accessibility tree and
  `screen_click` takes its `ref`; a point and a screenshot are for what
  the tree does not hold. Raw CDP, BiDi and adb stay in the adapter.
- **Targets and placements:**
  - browser: on the PC, Chrome for Testing headless in a sandbox of its
    own beside the engine's; on a cluster, garam's adapter sidecar with
    Chromium from the cluster's browser plugin (`browser/v1`). CDP
    travels `--remote-debugging-pipe`, never a port;
  - android: on the PC, the Android Emulator in a sandbox of its own;
    on a cluster, redroid (`android/v1`), with adb trusting the
    adapter's key alone;
  - ios: a Mac's Simulator, once there is one;
  - desktop, virtual: an X server in a sandbox, or `display/v1` in the
    cloud, where it is the default;
  - desktop, this desktop: the PC's own Wayland session through the
    RemoteDesktop and ScreenCast portals and libei, and nothing else.
- **Confinement.** A target's traffic leaves through the bot's egress
  gateway, sluice on a cluster; its cookies are the bot's own profile,
  out of the engine's sight; its downloads land in the workspace's
  `downloads/`. "This desktop" is the exception: the apps it drives
  are the person's own.
- **Watching and taking over** is the bot's Screen tab, beside Work and
  Settings: take over answers the bot `taken-over` until Hand back. On
  a cluster it is a preview: watching needs `iam:bot.read`, taking over
  `iam:bot.configure`.
- **Permission.** Each target is a connector name to the tool-call
  decision: `screen-browser`, `screen-android`, `screen-ios`,
  `screen-desktop` and `screen-this-desktop`. An organization forbids
  one through `bot.tool-call` on `context.tool`, deny winning on a PC.
- **"This desktop"** is an environment chosen when a bot is made. The
  engine stays in the OS sandbox; the adapter in the daemon holds the
  portal session. The owner confirms it once on the PC; the portal's
  indicator and garam's tray entry show it while the bot drives; a
  global shortcut through the GlobalShortcuts portal, or Stop, ends the
  session and pauses the task. Without the RemoteDesktop or the
  GlobalShortcuts portal, or on X11, it is not offered.
- **A plugin is the switch.** Installing a target's plugin declares the
  target; how interface 1 carries it is the bot domain's.
- **Order:** the browser, Android on the PC, the desktop target, Android
  in the cloud once `android/v1` is announced, iOS once a Mac runs the
  Simulator.

## Rationale

- [ADR-0366](./adr/0366-a-bot-works-a-browser-a-phone-or-a-desktop-through-one-versioned-set-of-screen-tools-and-this-desktop-is-a-target-its-owner-turns-on-with-a-visible-stop.md)
  — sauce's two decisions, the design under them, the answers from
  mvmd and sluice, and the alternatives not taken.
- [ADR-0248](./adr/0248-the-policy-service-decides-what-a-bot-does-on-its-pc-with-the-bot-as-principal-and-the-thing-it-does-it-on-as-context.md)
  — the tool-call decision a target's connector name is put to.
- [ADR-0356](./adr/0356-a-cluster-announces-its-sandbox-capabilities-on-its-runtimeclass-and-the-connector-reports-them-so-garam-enables-only-the-capabilities-and-versions-it-knows.md)
  — how garam learns what a cluster's sandboxes serve.
- [ADR-0343](./adr/0343-a-bot-workspaces-guest-port-is-previewed-at-its-own-subdomain-by-a-member-who-may-read-the-bot-under-a-session-of-that-subdomain-alone.md)
  — the preview a cluster's Screen tab is.

## Open questions

ADR-0366 §Open questions holds them: the redroid thresholds, a
browser across a suspend, the connector's busy hold, the PC's Android
system image, and a confirmation for an action with an effect outside
the bot.
