# Screen targets

How a bot works a browser, a phone or a desktop: the `screen` tools,
the targets behind them, who watches and stops them, and what each
placement needs.

**The browser target's `screen` tools are built** (`bot/pkg/screen`, served by the daemon at the Bot's socket) and **the daemon's Screen calls are built** (interface 12's release 0.25.0: list, watch, take over, hand back, input, clear profile, confirm a task); **the desktop shows a bot's targets on its page under Work** (`garam-desktop/frontend/src/bots/BotScreen.tsx`), and turns them on in the bot's settings. The other targets and the rest of this are not built. Each call is put to the organization's decision, carried to the daemon as the declaration annotation `bot.garam.sh/tool-call-forbidden` (the desktop writes it as it narrows the declaration), and no call is answered for a task its owner has not confirmed, except one the person started at the PC, which the message it came with says (the owner's own chat in the app, and nothing else, bot ADR 0156); the socket admits the daemon's uid alone. It is the direction
[ADR-0366](./adr/0366-a-bot-works-a-browser-a-phone-or-a-desktop-through-one-versioned-set-of-screen-tools-and-this-desktop-is-a-target-its-owner-turns-on-with-a-visible-stop.md)
took, with bot ADR 0106 for the bot domain's half. The first edition
is the browser on the PC and the Screen tab, by Theo's decision
approved by Cupa.

## Current decisions

- **One MCP server, `screen`, for every target.** Version 1 has six
  base tools every target serves: `screen_open`, `screen_read`,
  `screen_screenshot`, `screen_click`, `screen_type` and
  `screen_scroll`. Each takes a `target`, and `screen_targets` lists a
  bot's targets. An omitted `target` never means this desktop. A
  target kind adds tools named `<kind>_<verb>`. The browser opens
  `http` and `https` alone and refuses any other scheme at an open, a
  navigation and a redirect.
- **Its errors are part of the interface:** `target-required`,
  `stale-ref`, `taken-over`, `site-refused`, `path-refused`,
  `stopped`, `not-confirmed` and `resumed`. A `ref` is valid for one
  answer of `screen_read`, and a password field's value is never
  answered.
- **The version is the server's.** A new tool, optional member or
  error name is a minor change. A removed, renamed or weakened one is
  a new major, served as `screen2` beside `screen` for one release,
  under the same connector names.
- **Structure first, for the browser and android.** `screen_read`
  answers the accessibility tree and `screen_click` takes its `ref`. A
  click by a point answers the `ref` there, and the adapter counts both
  kinds of click. On this desktop structure is not promised.
- **Targets and placements:**
  - browser: on the PC, `chrome-headless-shell` from Chrome for
    Testing in a sandbox of its own, built as the engine's is with
    Landlock, with its own egress list and Chromium's own sandbox on
    (measured on Arch; Ubuntu is measured before the work is handed
    out); on a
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
  - A target's traffic leaves through its own gateway list, declared on
    the target apart from `permissions.egress` and narrowed by the
    organization in the same round (bot ADR 0106). No bare `*` host is
    declared, and the browser's socket has no secret and no trust
    bundle.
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
- **Chromium is kept current by a deadline.** The pin is
  `browser-pin.json` in garam's release storage, signed as a package
  is, with a version, a sha256 and a `notAfter` date. The daemon
  fetches the build when the target is installed, and reads the pin
  daily. The PM moves the pin within 7 days of a Chrome stable security
  release by changing `bot/browser/chrome-for-testing.json`, which each
  release tag turns into a signed pin with `notAfter` 21 days out and
  writes over the last one at `garam/browser/`, the one path the storage
  overwrites ([ADR-0368](./adr/0368-the-browser-targets-pin-is-made-from-a-version-file-in-the-repository-signed-by-each-release-tag-and-is-the-one-path-the-release-storage-overwrites.md)).
  The package carries the public key the daemon checks it by. The daemon
  refuses a pin older than the one it holds. A PC past its pin's
  `notAfter` turns the target off. On a cluster the plugin digest
  moves, and garam restarts the running browser Sandboxes.
- **Watching and taking over** is the Screen part of the bot's page, under
  Work. A PC's target is watched and taken over at that PC alone,
  through the daemon's socket, and the console says only that its
  screen is seen there. Take over answers the bot `taken-over` until
  Hand back.
  The desktop app carries a mark above every screen, outside that part,
  while a bot operates a target at that PC, the owner holds one or a
  watch looks at one; the mark has the instant stop, which takes over
  every target a bot operates in one press (the button, or Ctrl or
  Command + Shift + `.`) and so ends the bot's call at once. The part
  asks before it empties a profile and can hide what is typed into a
  held screen's field; the watch reads no frame over 8 MiB.
  While someone holds a target, the stream goes to them alone. A
  sign-in made then becomes the bot's, which the part says, and Clear
  profile empties it. A bot asks for a take over rather than solve a
  CAPTCHA. On a cluster it is a preview: watching needs
  `iam:bot.read`, and taking over needs `iam:bot.configure` with a token
  the connector puts in on a separate input channel. The cloud's
  virtual desktop is in the engine's Sandbox, so the engine can watch
  and join a take over there, which the part says.
- **Permission.** Each target is a connector name to the tool-call
  decision: `screen-browser`, `screen-browser-upload`,
  `screen-android`, `screen-android-install`, `screen-ios`,
  `screen-desktop` and `screen-this-desktop`. An organization forbids
  one through `bot.tool-call` on `context.tool`, deny winning on a PC,
  and a forbid closes a session within one 30-second round.
  `screen-this-desktop` is outside the system permit, so an
  organization's bot needs the organization's permit for it; this
  amends decision 3 of ADR-0248.
- **"This desktop"** is an environment chosen when a bot is made. The
  engine process stays in the OS sandbox, but that is no boundary here.
  The daemon holds the portal session as `garam-desktop`.
  - The owner confirms it once on the PC. The dialog says what the bot
    can reach, that the screen goes to the model provider, that the
    screen will not lock by itself, and which stop key is bound.
  - A session opens per task (Cupa's decision): a task the person gave
    at that PC is its own confirmation, and a task from elsewhere is
    asked about first.
  - While a session is open, garam takes no grant, confirmation, secret
    grant, organization join or resume. A PC has one session at a time,
    and no tool call opens or resumes one. The bot's terminal can still
    reach the PC's grant file and a console signed in in the person's
    browser, which is a stated risk.
  - The adapter asks for no clipboard and only the monitor source, and
    uses no AT-SPI at all (Cupa's decision), until the portals give a
    standard path for reading accessibility.
  - The portal's indicator and garam's tray entry show the session.
  - A session needs a bound GlobalShortcuts stop key. The key, Stop,
    the lock, a user switch, a suspend, the daemon ending or an
    organization's forbid close the session and pause the bot.
  - Where the key is inhibited, the tray and the lock remain. A stop
    ends the bot's input, not what it started from a terminal.
- **A plugin is the switch.** Installing a target's plugin declares the
  target; how interface 1 carries it is the bot domain's.
- **Order:**
  1. The browser on the PC and the Screen part of a bot's page.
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

- for sauce: the cloud Android path if redroid needs more than its
  allowance;
- to measure: Chromium's sandbox on Ubuntu, the stop key under a
  shortcut inhibitor, the minimum GNOME and KDE versions, and a browser
  across a suspend;
- for Leo: who refuses a loopback request on a cluster;
- other: the PC's Android image, an idle stop of the daemon's own, and
  a guest-side busy hint.
