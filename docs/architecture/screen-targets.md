# Screen targets

How a bot works a browser, a phone or a desktop: the `screen` tools,
the targets behind them, who watches and stops them, and what each
placement needs.

**None of this is built.** It is the direction
[ADR-0366](./adr/0366-a-bot-works-a-browser-a-phone-or-a-desktop-through-one-versioned-set-of-screen-tools-and-this-desktop-is-a-target-its-owner-turns-on-with-a-visible-stop.md)
took. The first edition is the browser on the PC and the Screen tab.

## Current decisions

- **One MCP server, `screen`, for every target.** Version 1 has six
  base tools every target serves: `screen_open`, `screen_read`,
  `screen_screenshot`, `screen_click`, `screen_type` and
  `screen_scroll`. Each takes a `target`, and `screen_targets` lists a
  bot's targets. An omitted `target` never means this desktop. A
  target kind adds tools named `<kind>_<verb>`.
- **Its errors are part of the interface:** `target-required`,
  `stale-ref`, `taken-over`, `site-refused`, `path-refused`,
  `stopped` and `resumed`. A `ref` is valid for one answer of
  `screen_read`, and a password field's value is never answered.
- **The version is the server's.** A new tool, optional member or
  error name is a minor change. A removed, renamed or weakened one is
  a new major, served as `screen2` beside `screen` for one release,
  under the same connector names.
- **Structure first, for the browser and android.** `screen_read`
  answers the accessibility tree and `screen_click` takes its `ref`. A
  click by a point answers the `ref` there, and the adapter counts both
  kinds of click. On this desktop structure is not promised.
- **Targets and placements:**
  - browser: on the PC, Chrome for Testing headless in a sandbox of its
    own with its own egress list and Chromium's own sandbox on; on a
    cluster, after the first edition, a Sandbox of its own with Chromium
    from the cluster's browser plugin (`browser/v1`). CDP travels
    `--remote-debugging-pipe`, never a port;
  - android: on the PC, the Android Emulator in a sandbox of its own;
    on a cluster, redroid alone in a Sandbox of its own under the
    `android/v1` allowance, never privileged;
  - ios: a Mac's Simulator, once there is one;
  - desktop, virtual: Xvfb in a sandbox on the PC, or `display/v1` in
    the engine's Sandbox in the cloud, where it is the default;
  - desktop, this desktop: the PC's own Wayland session through the
    RemoteDesktop (version 2 or later) and ScreenCast portals and libei,
    and nothing else.
- **A target that reads untrusted content is a trust domain of its
  own.** On a cluster one Pod is one trust domain (mvmd ADR 0193), so
  such a target is a Sandbox of its own. The engine reaches it through
  the connector's tool proxy. On the PC the `screen` server is the
  daemon's Unix socket.
- **Confinement.**
  - A target's traffic leaves through its own gateway list, and no bare
    `*` host is declared.
  - No browser request reaches a loopback, private, link-local or node
    address.
  - Its cookies are the bot's own profile, which the engine is not
    offered, and the browser does not trust the workspace CA.
  - A path a tool names is resolved inside the target's sandbox,
    refusing links.
  - Downloads land in `/workspace/downloads` with no execute bit.
  - "This desktop" is the exception: the bot can do whatever its owner
    can at the keyboard, and nothing structural stops what the screen
    tells it.
- **Chromium is kept current by a deadline.** The PC's pin moves within
  7 days of a Chrome stable security release, and a pin 14 days behind
  turns the target off. On a cluster the plugin digest moves, and garam
  restarts the running browser Sandboxes.
- **Watching and taking over** is the bot's Screen tab, beside Work and
  Settings. Take over answers the bot `taken-over` until Hand back.
  While someone holds a target, the stream goes to them alone. A
  sign-in made then becomes the bot's, which the tab says, and Clear
  profile empties it. A bot asks for a take over rather than solve a
  CAPTCHA. On a cluster it is a preview: watching needs
  `iam:bot.read`, and taking over needs `iam:bot.configure` with a token
  the connector puts in on a separate input channel.
- **Permission.** Each target is a connector name to the tool-call
  decision: `screen-browser`, `screen-browser-upload`,
  `screen-android`, `screen-android-install`, `screen-ios`,
  `screen-desktop` and `screen-this-desktop`. An organization forbids
  one through `bot.tool-call` on `context.tool`, deny winning on a PC,
  and a forbid closes a session at once. `screen-this-desktop` is
  outside the system permit, so an organization's bot needs the
  organization's permit for it.
- **"This desktop"** is an environment chosen when a bot is made. The
  engine process stays in the OS sandbox, but that is no boundary here.
  The daemon holds the portal session as `garam-desktop`.
  - The owner confirms it once on the PC. The dialog says what the bot
    can reach, that the screen goes to the model provider, that the
    screen will not lock by itself, and which stop key is bound.
  - While a session is open, garam takes no grant, confirmation, secret
    grant, organization join or resume. A PC has one session at a time,
    and no tool call opens or resumes one.
  - The adapter asks for no clipboard, only the monitor source, and no
    AT-SPI input. It reads AT-SPI only once sauce allows it.
  - The portal's indicator and garam's tray entry show the session.
  - A session needs a bound GlobalShortcuts stop key. The key, Stop,
    the lock, a user switch, a suspend, the daemon ending or an
    organization's forbid close the session and pause the bot.
  - Where the key is inhibited, the tray and the lock remain.
- **A plugin is the switch.** Installing a target's plugin declares the
  target; how interface 1 carries it is the bot domain's.
- **Order:**
  1. The browser on the PC and the Screen tab.
  2. The browser on a cluster.
  3. Android on the PC.
  4. The desktop target.
  5. Android in the cloud, once `android/v1` is announced.
  6. iOS, once a Mac runs the Simulator.

## Rationale

- [ADR-0366](./adr/0366-a-bot-works-a-browser-a-phone-or-a-desktop-through-one-versioned-set-of-screen-tools-and-this-desktop-is-a-target-its-owner-turns-on-with-a-visible-stop.md)
  — sauce's two decisions, the design under them, the review and the
  answers from mvmd and sluice it takes in, the measurement of
  Chromium's sandbox, and the alternatives not taken.
- [ADR-0248](./adr/0248-the-policy-service-decides-what-a-bot-does-on-its-pc-with-the-bot-as-principal-and-the-thing-it-does-it-on-as-context.md)
  — the tool-call decision a target's connector name is put to.
- [ADR-0356](./adr/0356-a-cluster-announces-its-sandbox-capabilities-on-its-runtimeclass-and-the-connector-reports-them-so-garam-enables-only-the-capabilities-and-versions-it-knows.md)
  — how garam learns what a cluster's sandboxes serve.
- [ADR-0343](./adr/0343-a-bot-workspaces-guest-port-is-previewed-at-its-own-subdomain-by-a-member-who-may-read-the-bot-under-a-session-of-that-subdomain-alone.md)
  — the preview a cluster's Screen tab is.

## Open questions

ADR-0366 §Open questions holds them:

- for sauce: the redroid thresholds, AT-SPI reading on this desktop, a
  confirmation per task or per effect, and the cloud Android path if
  redroid needs more than its allowance;
- to measure: Chromium's sandbox on Ubuntu, the stop key under a
  shortcut inhibitor, the minimum GNOME and KDE versions, and a browser
  across a suspend;
- other: the PC's Android image, an idle stop of the daemon's own, and
  a guest-side busy hint.
