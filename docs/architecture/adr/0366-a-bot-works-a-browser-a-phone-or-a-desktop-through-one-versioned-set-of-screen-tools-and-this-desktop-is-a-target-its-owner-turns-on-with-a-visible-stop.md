# ADR 0366: a bot works a browser, a phone or a desktop through one versioned set of screen tools, and this desktop is a target its owner turns on with a visible stop

> Status: accepted
> Date: 2026-12-21

The number is the one the PM reserved for this work; 0365 is taken by
the Chat and Bots work (#3229). The two decisions below are sauce's,
relayed by Cupa on 2026-12-21 (orca mail `msg_0d703ed5d823` and
`msg_4124c1c43e74`), and are written as given. The design under them
is this ADR's; each choice in it names the alternative and why it was
not taken.

## Context

- **A bot has no hands for a screen.** Its tools are MCP servers that
  call APIs (bot ADR 0099 decision 6). A site with no API, an Android
  app, an iOS app and a desktop program are out of reach, and today the
  host sandbox hides the display from the engine on purpose (bot ADR
  0099 decision 4).
- **What a place offers is announced.** A cluster says what its
  sandboxes serve on its RuntimeClass
  ([ADR-0356](./0356-a-cluster-announces-its-sandbox-capabilities-on-its-runtimeclass-and-the-connector-reports-them-so-garam-enables-only-the-capabilities-and-versions-it-knows.md)),
  in the names garamsh/sandbox-capabilities 1.0.0-rc.3 defines.
  `display/v1` is already one of them: Xvfb on `DISPLAY=:1` with VNC
  over WebSocket on guest port 6080, reached only through the node API's
  port proxy. No name covers a browser, a phone or input.
- **What a bot may do is a Cedar decision.** `spec.permissions` become
  Cedar policies
  ([ADR-0189](./0189-a-bot-garam-declares-is-an-iam-principal-whose-connector-exchanges-for-its-token-and-one-cedar-policy-decides-what-it-may-do.md));
  on a PC the organization's `bot.tool-call`, `bot.site-reach` and
  `bot.secret-use` decisions stand over the PC's own rules, deny
  winning
  ([ADR-0248](./0248-the-policy-service-decides-what-a-bot-does-on-its-pc-with-the-bot-as-principal-and-the-thing-it-does-it-on-as-context.md),
  bot ADR 0080). The desktop's `tool.call` check names a connector as
  its resource (`garam-desktop/internal/permission/permission.go`).
- **Egress already has one path.** A desktop bot's traffic leaves
  through its egress gateway (bot ADR 0099 decision 5), narrowed by the
  organization's site-reach decisions (bot ADR 0083); a cluster's leaves
  through sluice where `egress/v1` is announced.
- **Linux on Wayland gives no program another's screen or input.** A
  program reaches the session's screen and input only through
  xdg-desktop-portal's `org.freedesktop.portal.ScreenCast` and
  `org.freedesktop.portal.RemoteDesktop` interfaces, the input as a
  libei connection the RemoteDesktop portal's `ConnectToEIS` hands over
  (first released in xdg-desktop-portal 1.17.0). The compositor asks
  the person and shows that a session is shared. A backend that does
  not implement RemoteDesktop leaves no path: xdg-desktop-portal-wlr
  v0.9.0 lists only Screenshot and ScreenCast in `wlr.portal`, and its
  RemoteDesktop arrived on `main` in commit
  1c62820c16566dcb062f394782ac73b3b00c7f45 (2026-12-17), in no release
  yet.

## Decision

### Decision A (sauce, 2026-12-21, `msg_0d703ed5d823`)

1. **Desktop and cloud both, in the next release.**
2. **High-level, versioned MCP tools** (open, click, type, read the
   screen, screenshot). Raw CDP, WebDriver BiDi and adb are used only
   inside an adapter and never reach the bot.
3. **One abstraction, a "target with a screen"** — browser, android,
   ios, and later desktop — with an extension per target kind.
4. **The browser, android and ios capabilities go into
   sandbox-capabilities v1** (garamsh/sandbox-capabilities, Leo's).
5. **One interface in a garam tab to watch, take over and hand back.**
6. **All egress goes through sluice; cookies live only in the bot's
   profile; downloads land only in the workspace.**
7. **Order:** the browser (desktop and cloud) → Android on the desktop
   → Android in the cloud after nested virtualization on aurora is
   measured → iOS once a Mac is available.
8. **A bot turns a target on by installing a plugin.**

### Decision B (sauce, 2026-12-21, `msg_4124c1c43e74`)

1. **"This desktop" is an environment a bot can be made with**: the
   agent works in the PC's own user session and its apps. The default
   stays the OS sandbox, as today.
2. **Turning it on is confirmed once; while the bot drives, that is
   always shown; one key stops it at once.**
3. **Driving the desktop (seeing and pressing) is one more target of
   the "target with a screen"**: the same base actions, its own
   extension.
4. **The browser and phone targets stay and are not replaced by it.**
   They are driven by structure (CDP, adb), which is faster and exact,
   does not take the person's screen, and is isolated. A bot uses
   structure where it works and drives a screen only for an app
   structure cannot reach.
5. **An isolated virtual desktop** (inside a sandbox or a VM) can be
   chosen as well, and in the cloud it is the default.
6. **On Linux Wayland, "this desktop" goes through the standard
   portals** (xdg-desktop-portal RemoteDesktop and ScreenCast, input
   by libei), and through nothing else.

### Design

#### 1. The tools and their version rule

One MCP server, `screen`, serves every target of a bot. Version 1 has
six base tools, each served for every target kind:

| Tool | Does |
|---|---|
| `screen_open` | Opens a URL (browser), an app by package or intent (android), a bundle id (ios), or an application by its desktop file id (desktop) |
| `screen_read` | Answers the screen as structure: elements with a role, a name, a value, bounds and a `ref` valid until the next change; empty where the target has none |
| `screen_screenshot` | Answers an image of the screen or of one element |
| `screen_click` | Clicks, taps or long-presses an element by `ref`, or a point |
| `screen_type` | Types text into an element by `ref` or the focus, and presses named keys and chords |
| `screen_scroll` | Scrolls an element or the screen by a direction and an amount |

- **Every tool takes `target`**, the id of one of the bot's targets;
  `screen_targets` lists them with their kind and whether a person has
  taken one over. A bot with one target may omit it.
- **Each target kind adds an extension**, tools named
  `<kind>_<verb>`: `browser_tabs`, `browser_navigate` (back, forward,
  reload) and `browser_upload` (a file of the workspace into a file
  chooser); `android_install` (an APK of the workspace) and
  `android_system` (back, home, recents, rotate); `desktop_windows`
  (list and focus windows). ios's is reserved and written when the
  target is built.
- **The version is the server's, not a tool's.** `serverInfo.version`
  says `1.<minor>`. A new tool, a new optional argument or a new member
  of an answer is a minor change; a removed or renamed tool or
  argument, a changed type or a weaker answer is a new major, served as
  a second server `screen2` beside `screen` for one release. This is
  sandbox-capabilities' own version rule, so one rule covers both ends.
- **Structure first is in the tools, not only in the instructions.**
  `screen_read` is answered from the accessibility tree (browser: CDP's
  accessibility domain; android: UIAutomator's hierarchy; desktop:
  AT-SPI where the app exposes it), and `screen_click` by `ref` is
  exact; a point is for what has no `ref`. The tool descriptions say so,
  and the desktop target's `screen_read` answers what AT-SPI holds, so
  a bot reaches for a screenshot only where the tree is empty.

Rejected:

- **Raw CDP or adb as the bot's tool.** Each target would teach the
  bot another protocol, a CDP call reaches past the profile and the
  download folder this ADR confines, and decision A.2 rules it out.
- **One MCP server per target kind with its own base tools.** The base
  would drift per kind, which decision B.3 rules out.
- **A version in each tool name** (`screen_click_v1`). A bot's prompt
  and the organization's policy would name versions; the server is the
  unit an engine loads.

#### 2. The target and its adapter

A target is a kind (`browser`, `android`, `ios`, `desktop`), a
placement, and an id. The MCP server holds one adapter per target; the
adapter alone speaks the raw protocol and holds the raw endpoint.

| Kind | Placement | Adapter speaks |
|---|---|---|
| browser | PC: its own sandbox beside the engine's | CDP to Chromium (Chrome for Testing, pinned by version) |
| browser | cluster: garam's sidecar container of the bot's Sandbox, Chromium from the cluster's browser plugin | CDP to Chromium |
| android | PC: the Android Emulator in its own sandbox | adb and UIAutomator |
| android | cluster: redroid in a container of the Sandbox, after the aurora measurement (§7) | adb and UIAutomator |
| ios | a Mac: the Simulator | XCUITest through WebDriverAgent |
| desktop, virtual | PC or cluster: an X server in a sandbox or the VM | XTEST, X screen reads and AT-SPI |
| desktop, this desktop | the PC's own Wayland session | the RemoteDesktop and ScreenCast portals, libei, AT-SPI |

- **The engine never holds an endpoint.** On the PC the `screen` server
  is a tool the daemon serves at a socket, as it serves its other
  controller-mode tools; the browser and emulator run in sandboxes of
  their own, made with the same `/usr/lib/garam/bwrap`
  ([ADR-0361](./0361-the-deb-attaches-an-apparmor-profile-to-its-own-copy-of-bubblewrap-so-the-daemons-sandbox-can-make-a-user-namespace-without-changing-any-other-programs-profile.md)),
  and the engine's sandbox has a network namespace of its own
  (`--unshare-net`, `bot/pkg/hostworkspace/bubblewrap.go`), so their
  ports are out of its reach. On a cluster the adapter is a sidecar
  container garam ships (`multi-container/v1`); the cluster's browser
  plugin is listed for that container, so Chromium is installed there
  and not in the engine's. The adapter serves MCP to the engine on the
  Sandbox's loopback.
- **CDP travels a pipe, never a port.** The adapter starts Chromium
  itself with `--remote-debugging-pipe`, so no DevTools port is opened.
  A Sandbox's containers share one network, so a loopback port would be
  the engine's to reach. adb has no pipe: the cloud's redroid runs with
  `ro.adb.secure=1` and trusts the adapter's key alone.
- **The browser is headless and its screen is a CDP screencast.** No
  display is needed, so the engine's sandbox keeps hiding the display
  (bot ADR 0099 decision 4), and a person's screen is never taken.
- **The cookie jar is the bot's own browser profile, out of the
  engine's sight**: on the PC a folder of the bot's state bound into the
  browser's sandbox alone, on a cluster a path on the sidecar's root
  disk that garam's sidecar image names. It is never a person's browser
  profile, and the engine reads no cookie. Downloads are set by CDP to
  the workspace's `downloads/` folder, the one folder of the workspace
  the browser can write.

Rejected:

- **Drive the person's installed Chrome.** Its profile holds the
  person's cookies, which decision A.6 keeps out, and its version moves
  under the adapter.
- **Run the browser inside the engine's sandbox.** The engine would
  read the profile's cookies and could start the browser with flags of
  its own, stepping around the adapter.
- **A headful browser on `display/v1` in the cloud.** The PC has no
  display to give it, and a headless browser lets the PC and the
  cluster run one adapter.
- **garam's sidecar image carries Chromium itself.** mvmd ships it as a
  default plugin baked into template snapshots (mvmd ADR 0182, 0184),
  so garam would keep a second copy current for no gain; garam's image
  carries the adapter alone.
- **Chromium with `--no-sandbox`.** It would be the one program of a
  bot that reads untrusted pages with no sandbox of its own; mvmd turns
  on seccomp and user namespaces in its guest kernel instead (§8).

#### 3. Watching, taking over and handing back

- **The bot's screen gains a Screen tab** beside Work and Settings,
  in the desktop and in the console alike: one view per target, live.
  The browser and android targets stream their own screencast; a
  virtual desktop streams `display/v1`'s VNC; this desktop shows no
  view, since the person is looking at it.
- **Take over** sends the person's pointer and keys to the target and
  answers every tool call of the bot on that target with
  `taken-over` until the person presses **Hand back**. The bot is told
  in the tool answer, and waits or works on another target.
- **On a cluster the view is a preview** in
  [ADR-0343](./0343-a-bot-workspaces-guest-port-is-previewed-at-its-own-subdomain-by-a-member-who-may-read-the-bot-under-a-session-of-that-subdomain-alone.md)'s
  sense: watching needs `iam:bot.read`, taking over `iam:bot.configure`.

Rejected:

- **A separate viewer app** (a VNC client). It splits one bot's work
  over two windows and takes no part in garam's authorization.
- **A new action for taking over.** No case yet divides who may take
  over a bot's screen from who may change the bot; one is added when
  one does.

#### 4. Permission, confirmation and Cedar

- **Each target is a connector to the tool-call decision.** The
  connector names are `screen-browser`, `screen-android`, `screen-ios`,
  `screen-desktop` and `screen-this-desktop`. An organization forbids
  one with `bot.tool-call` on `context.tool`
  ([ADR-0248](./0248-the-policy-service-decides-what-a-bot-does-on-its-pc-with-the-bot-as-principal-and-the-thing-it-does-it-on-as-context.md)),
  and on a PC that forbid stands over the owner's grant, deny winning
  (bot ADR 0080). No action is added to the `iam` manifest.
- **A URL the browser opens is a site reach.** The gateway enforces the
  bot's declared hosts, narrowed by the organization (bot ADR 0083), so
  a refused host is refused there; `screen_open` answers it as
  `site-refused` with the host. On a cluster a browser target declares
  the bare `*` host on ports 80 and 443 (§8) only for a bot whose
  organization forbids no site reach: sluice has no deny list, so a `*`
  would carry no forbid of one site, and such a bot's browser reaches
  its declared hosts alone.
- **"This desktop" is confirmed once, by the owner, on this PC.** The
  dialog says the bot will see and press anything in the session, its
  apps' sign-ins included, and names the stop key. The answer is the
  PC's own grant (`tool.call` on `screen-this-desktop`), kept with the
  PC's other grants; the portal's own consent dialog follows it, and
  its restore token is kept so the portal does not ask at every task.
  A registered bot of an organization also needs that organization's
  `bot.tool-call` on `screen-this-desktop` to allow it.

Rejected:

- **Confirm every action.** A bot that waits on a person per click is
  no help; the indicator and the stop key are the control decision B.2
  names.
- **A Cedar entity per target.** Nothing feeds one, as ADR-0248 found
  for a tool and a site.

#### 5. The OS sandbox and "this desktop"

- **The engine stays in the OS sandbox in "this desktop" too.** Its
  files, its network and its login are what bot ADR 0099 sets; what the
  environment adds is the `screen-this-desktop` target, whose adapter
  runs in the daemon outside the sandbox and holds the portal session.
  The engine reaches the session only through the `screen` socket.
- **What that does not cover is said where the choice is made.** The
  apps the bot drives are the person's own, with the person's sign-ins
  and network. Decision A.6's confinement (sluice, the bot's profile,
  the workspace) holds for the browser, android and virtual desktop
  targets and cannot hold for this one.
- **A virtual desktop is an X server in a sandbox of its own**: Xvfb
  on the PC, whose apps are the PC's installed ones bound read-only,
  and `display/v1` in the cloud, whose apps are the image's. Either way
  the workspace is their home and their network is the bot's gateway.
  One adapter drives both.
- **Linux sessions on Wayland alone, through the portals.** An X11
  session is not offered: any X client injects input there without the
  compositor's consent or indicator. A Wayland session whose portal
  backend lacks RemoteDesktop is told so, and the environment is not
  offered on it.

Rejected:

- **Run the engine unsandboxed in "this desktop".** The engine would
  read every file and reach every host, where the bot needs only the
  screen; the developer mode without a sandbox already exists for that
  (ADR-0220 decision 4).
- **XTEST or `ydotool` on the person's session.** `ydotool` writes to
  `/dev/uinput`, a device below the compositor that no portal asks
  about, and decision B.6 rules both out.

#### 6. The stop key and the indicator

- **While a bot drives this desktop, garam shows it always**: the
  portal's own sharing indicator, which the compositor draws, and
  garam's tray entry naming the bot, with a Stop item.
- **The stop key is a global shortcut** registered through the
  GlobalShortcuts portal (preferred trigger `Ctrl+Alt+Shift+Escape`; the
  compositor may let the person bind another, and the confirmation
  dialog names the one bound). Pressing it, or Stop, closes the
  RemoteDesktop session at once, which ends the libei connection, and
  holds the bot's current task as paused. Turning the environment on
  again needs no new confirmation; using it after a stop needs the bot
  to be resumed by a person.
- **No GlobalShortcuts portal, no environment.** Where the portal is
  missing, "this desktop" is not offered, since a stop that needs a
  window to be found is not at once.

Rejected:

- **A key garam grabs itself.** Wayland gives no program a global key
  outside the portal.
- **Stop on any input of the person.** libei input and the person's
  are not told apart reliably by a client, so a stop would fire on the
  bot's own events.

#### 7. The virtual desktop, the phone and idling in the cloud

Answered by Leo (MVMD Lead) on 2026-12-21 against mvmd `dev` at
b4c84543, sandbox-capabilities `main` at 50a55d1 and sluice `dev` at
7667011 (orca mail `msg_e556b9d1304a`); the mvmd-side decisions are
his.

- **The cloud's virtual desktop is `display/v1` as it stands**: Xvfb on
  `:1` with no extension turned off, X11 and no Wayland. The adapter
  drives it from inside the VM with XTEST and X screen reads, as
  x11vnc already does, so nothing but the person's VNC view crosses the
  port proxy. mvmd adds a test of XTEST to its display plugin.
- **Android in the cloud is redroid, with binder built into the guest
  kernel.** No mvmd VM has nested KVM: neither Firecracker nor Cloud
  Hypervisor offers it, and aurora's bot nodes are already nested, so
  an emulator would be a third level. redroid keeps the snapshot path
  unchanged. mvmd measures it with mvm-bench on an aurora bot node that
  Infra Lead (Ian) provides, by four numbers: boot to the home screen,
  resident memory per instance, frame rate over VNC, and wake time from
  suspend. The thresholds are sauce's to set. mvmd ADR 0122 item 14
  (the SDK with the emulator) is amended to this by mvmd.
- **A suspend ends the view, not the work.** Memory is kept, but the
  VNC WebSocket ends and the Screen tab reconnects; a restore can give
  the VM new addresses, so in-guest TCP connections die and a page
  reloads; only `CLOCK_REALTIME` is set again; there is no GPU.
- **A bot browsing is busy.** A bot that works its browser makes no
  node API call, and a Sandbox with none is paused under mvmd's
  `--idle-after`. The connector holds a Sandbox awake while its bot
  holds a task, by a node API call as often as the idle time needs,
  and a Screen tab being watched holds it by its own traffic.

#### 8. sandbox-capabilities v1 entries (draft)

Proposed for garamsh/sandbox-capabilities 1.0.0-rc.4, as minor
additions; no other capability's version changes.

- **`browser/v1`.** Needs `plugins`. Listing the implementation's
  browser plugin (its reference from configuration) for a container
  installs a Chromium-family browser there, which is not started: the
  caller starts it, with the profile and download paths it chooses.
  The guest kernel has seccomp and user namespaces, so the browser runs
  with its own sandbox and never with `--no-sandbox`. Without it, a
  caller offers no cloud browser target. mvmd announces it once that
  kernel ships.
- **`android/v1`.** A container of the Sandbox can run redroid: binder
  is in the guest kernel. Not announced before the measurement of §7.
- **`ios/v1`.** Not written into the spec: the name is reserved here
  alone, and a caller ignores a name it does not know.
- **`display/v1`, a compatible addition.** Programs in the sandbox may
  inject input on `DISPLAY=:1` with XTEST.
- **`egress/v1`, a compatible addition.** An `EgressPolicy` host may be
  a bare `*` for one port, which allows every public host on it;
  private, loopback and node addresses stay refused. Today a host is
  a name or `*.name`, one port an entry, 256 entries at most, with no
  deny list; QUIC and other UDP are dropped and TLS without SNI is
  closed, so a browser falls back to TCP. A host with no bound secret
  is tunnelled unopened (sluice ADR 0003).

#### 9. Order and the first edition

1. **First edition (next release): the browser, on the PC and on a
   cluster.** The `screen` server version 1 with the base tools and the
   browser extension; the PC's browser sandbox; the cluster's sidecar
   where `browser/v1`, `multi-container/v1`, `node-api/v1` and
   `egress/v1` are announced; the Screen tab with watch, take over and
   hand back; the `screen-browser` connector name in the tool-call
   decision; the plugin that turns it on.
2. Android on the PC.
3. The desktop target: a virtual desktop on the PC and in the cloud,
   then "this desktop" on a Linux Wayland session.
4. Android in the cloud, once `android/v1` is announced.
5. iOS, once a Mac host runs the Simulator.

- **The plugin is the switch.** A target is a plugin of the bot,
  listed in the bot's settings beside its other plugins; installing it
  declares the target, and on a cluster the place writes the sidecar.
  How the declaration is written in interface 1 is the bot domain's,
  under `bot/`, in a bot ADR of its own.

Rejected:

- **Ship the browser after a common desktop target.** The browser is
  the one target decision A.7 puts first, and it needs no display.

## Consequences

- A bot reaches sites without an API, and later apps, with one set of
  tools whose names do not change between targets.
- The bot domain owes an interface change: the plugin that declares a
  target, and the daemon's `screen` socket.
- garam ships a sidecar image with the adapter; Chromium's security
  releases reach the cloud through mvmd's browser plugin, and the PC
  through the pinned Chrome for Testing build garam moves.
- mvmd and sluice owe, once this merges: the browser plugin and a guest
  kernel with seccomp and user namespaces, binder in the guest kernel
  and the redroid measurement, the bare `*` host, and the
  sandbox-capabilities pull request of §8. Leo files them.
- The cloud browser waits on mvmd's kernel: until `browser/v1` is
  announced, the first edition's browser is the PC's alone.
- "This desktop" is Linux on Wayland alone at first; macOS and Windows
  need their own capture and input permissions and a later ADR.
- An organization that does not want a target forbids its connector
  name; it can do so today, before any target is built.

## Signs the decision was wrong

- Bots reach for `screen_screenshot` and a point where `screen_read`
  holds the element, often enough that structure first is not what
  happens.
- The base set grows a tool that one target kind cannot serve, which
  means the abstraction is wider than the targets share.
- People take over a bot's screen to finish most tasks, which means
  the tools are not enough for the work.
- A bot on "this desktop" does something its owner did not expect
  before the stop key ends it, or people do not find the stop key when
  they need it.
- Browsing through sluice breaks sites often enough that operators
  open egress wide for the browser target, which undoes decision A.6.

## Open questions

The seven questions put to Leo on 2026-12-21 (`msg_a2385e82383a`) are
answered in §2, §7 and §8. Still open:

- **The redroid thresholds**: the boot time, memory, frame rate and
  wake time at which `android/v1` is announced. sauce's.
- **Suspend with a browser running**: mvmd measures it with the browser
  plugin's work; until then a page that reloads after a restore is the
  expected case, not a defect.
- **The connector's busy hold** (§7) assumes a node API call keeps a
  Sandbox awake; whether a guest-side busy hint in `node-wake` would
  serve better is for the spec.
- **The PC's Android system image**: an AOSP image needs no licence
  acceptance, a Google Play image does.
- **An action with an effect outside the bot** (a purchase, a message
  sent from a person's app): whether it needs a confirmation beyond
  §4's.
