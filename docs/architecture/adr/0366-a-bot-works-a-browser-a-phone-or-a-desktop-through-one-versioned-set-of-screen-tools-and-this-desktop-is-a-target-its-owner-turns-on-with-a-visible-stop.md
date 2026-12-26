# ADR 0366: a bot works a browser, a phone or a desktop through one versioned set of screen tools, and this desktop is a target its owner turns on with a visible stop

> Status: accepted; amends decision 3 of [ADR-0248](./0248-the-policy-service-decides-what-a-bot-does-on-its-pc-with-the-bot-as-principal-and-the-thing-it-does-it-on-as-context.md)
> Date: 2026-12-21

The number is the one the PM reserved for this work; 0365 is taken by
the Chat and Bots work (#3229). Decisions A and B are sauce's,
relayed by Cupa on 2026-12-21 (orca mail `msg_0d703ed5d823` and
`msg_4124c1c43e74`); decision C is Cupa's; the first edition's scope is
Theo's, approved by Cupa. All are written as given. The design under
them is this ADR's; each choice in it names the alternative and why it
was not taken.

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

### Decision C (Cupa, 2026-12-21, orca mail `msg_c9da98ca1ff8`)

Cupa answered the three open questions put to sauce, relayed by Theo.

1. **Cloud Android (redroid): the two pass-or-fail conditions of §8
   and the provisional numbers are approved.** The five test apps,
   chosen by the lead as typical of real use, are KakaoTalk, Slack,
   Google Maps, Coupang and Toss (§8 says what each tests).
2. **No reading of the screen through AT-SPI.** The portals alone, as
   decision B.6 says. Reading by structure is more exact, so this is
   looked at again if the portals gain a standard path for reading
   accessibility.
3. **Driving this desktop is confirmed per task.** A task the person
   gave at that PC counts as its confirmation; a task that came from
   elsewhere, such as a chat or an automation, is asked about before
   the session opens.

### Decision (Theo, 2026-12-21; approved by Cupa)

**The first edition is the browser on the PC and the Screen tab.** The
cloud browser, which decision A.1 put in the next release, comes after
it: it waits on mvmd's guest kernel with seccomp and user namespaces
and on a Sandbox of its own (§2). Android in the cloud is measured on
redroid instead of on nested virtualization on aurora, which decision
A.7 named, because no mvmd VM offers nested virtualization (§8). The
lead took both on the first design review's advice, and Cupa approved
them.

### Design

The design was reviewed on 2026-12-21 (a Fable design review of head
4457bf4c2fb1cd52b80b23d43372f471821938fe, kept by the PM). That review
found five blocking points and nine fixes, which this text takes in.
A second review of head b87a843a6e845f977a2e85dabde0451496c3be50 found
ten more points, which it takes in too. Leo (MVMD Lead) answered two
rounds of questions on mvmd, sluice and the spec (orca mail
`msg_e556b9d1304a` and `msg_f99cb97bebe5`, against mvmd `dev` at
b4c84543 and sluice `dev` at 7667011). The mvmd-side decisions quoted
here are his.

#### 1. The tools and their version rule

One MCP server, `screen`, serves every target of a bot. Version 1 has
six base tools, each served for every target kind:

| Tool | Does |
|---|---|
| `screen_open` | Opens an `http` or `https` URL (browser), an app by package or intent (android), a bundle id (ios), or an application by its desktop file id alone, with no argument or URI (desktop) |
| `screen_read` | Answers the screen as structure: elements with a role, a name, a value, bounds and a `ref`; empty where the target has none |
| `screen_screenshot` | Answers an image of the screen or of one element |
| `screen_click` | Clicks, taps or long-presses an element by `ref`, or a point |
| `screen_type` | Types text into an element by `ref` or the focus, and presses named keys and chords |
| `screen_scroll` | Scrolls an element or the screen by a direction and an amount |

- **Every tool takes `target`**, the id of one of the bot's targets;
  `screen_targets` lists them with their kind and whether a person has
  taken one over. A bot with one target may omit it, and an omitted
  `target` never means this desktop: a call that omits it while this
  desktop is one of the bot's targets is refused with
  `target-required`.
- **Each target kind adds an extension**, tools named
  `<kind>_<verb>`: `browser_tabs`, `browser_navigate` (back, forward,
  reload) and `browser_upload` (a file of the workspace into a file
  chooser); `android_install` (an APK of the workspace) and
  `android_system` (back, home, recents, rotate); `desktop_windows`
  (list and focus windows), served by the virtual desktop alone,
  since Wayland gives no client a way to list or focus another's
  windows. ios's extension is reserved and written when the target is
  built.
- **The browser opens `http` and `https` alone.** The adapter refuses
  any other scheme (`file:`, `chrome:`, `devtools:`, `view-source:`,
  `javascript:`, `data:` and the rest) at `screen_open`, at a
  navigation and at a redirect, with `site-refused`. A `file:` URL
  would pass no gateway, and a file Chromium cannot render it treats
  as a download, so one call would bring the profile's cookie store
  into `downloads/`.
- **A `ref` is valid for one answer of `screen_read`.** Any later
  answer, or a navigation, makes the earlier refs stale, and a call
  with a stale `ref` is refused with `stale-ref` rather than pressing
  whatever is there now. The `ref` a click by a point answers belongs
  to the latest answer of `screen_read`, and is stale with it.
- **A value of a password field is never answered**, by `screen_read`
  or in any other answer.
- **The errors are part of the interface:**

| Error | Means |
|---|---|
| `target-required` | `target` was omitted where it may not be |
| `stale-ref` | The `ref` is from an earlier answer |
| `taken-over` | A person holds the target; the bot waits or works elsewhere |
| `site-refused` | The gateway refused the host, named in the answer |
| `path-refused` | A path is outside the workspace, is a link, or crosses one |
| `stopped` | This desktop's session was closed (§7) |
| `not-confirmed` | This desktop's session waits for a person to confirm the task (§4) |
| `resumed` | The target was restored from a suspend; read it again |

- **The version is the server's, not a tool's.** `serverInfo.version`
  says `1.<minor>`, and a bot learns a minor change from `tools/list`,
  which is what an engine reads. A new tool, a new optional argument, a
  new member of an answer or a new error name is a minor change; a
  removed or renamed tool or argument, a changed type, a changed `ref`
  meaning or a weaker answer is a new major. A new major is served as a
  second server, `screen2`, beside `screen` for one release, under the
  same connector names (§4), so a new major never steps around a
  forbid. The extensions share the server's version: an ios extension
  is a minor change, and a breaking change to android's is a major for
  every target. This is sandbox-capabilities' own version rule, so one
  rule covers both ends.
- **Structure first is in the tools, not only in the instructions.**
  For the browser and android, `screen_read` answers the accessibility
  tree (CDP's accessibility domain; UIAutomator's hierarchy), and
  `screen_click` by `ref` is exact. A click by a point answers the
  `ref` of the element at that point, so the next call can use it, and
  the adapter counts calls by `ref` and by point per target, which is
  what the first sign below is measured by. On this desktop structure
  is weak and is not promised: AT-SPI on Wayland gives no screen
  coordinates, so a `ref` cannot become a libei point, and a press by
  `ref` would need AT-SPI's own input, which §5 forbids. There a
  screenshot and a point are the normal path.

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
| browser | PC: a sandbox of its own beside the engine's | CDP to Chrome for Testing, over a pipe |
| browser | cluster: a Sandbox of its own, after the first edition | CDP to Chromium from the cluster's browser plugin, over a pipe |
| android | PC: the Android Emulator in a sandbox of its own | adb and UIAutomator |
| android | cluster: redroid alone in a Sandbox of its own, after the measurement of §7 | adb and UIAutomator |
| ios | a Mac: the Simulator | XCUITest through WebDriverAgent |
| desktop, virtual | PC: Xvfb in a sandbox of its own; cluster: `display/v1` in the engine's Sandbox | XTEST, X screen reads and AT-SPI |
| desktop, this desktop | the PC's own Wayland session | the RemoteDesktop and ScreenCast portals and libei; no AT-SPI (decision C.2) |

- **A target that reads untrusted content is a trust domain of its
  own.** On a cluster that is a Sandbox of its own. Leo's ruling for
  mvmd is that one Pod is one trust domain, permanently: its containers
  share the network, IPC and UTS namespaces, `/dev/shm` and the root
  disk that holds every writable layer, and no seccomp or AppArmor is
  applied in the guest (mvmd ADR 0193 items 3.2 and 3.4). The egress
  principal is the Pod's (item 6.4), and mvmd will add no
  per-container network, IPC or egress identity. A browser sidecar
  beside the engine would put the engine on the browser's egress and
  the page on the engine's loopback. So the cloud browser and the cloud
  Android each run in a Sandbox of their own, with their own
  `EgressPolicy`. The engine reaches their adapter only through the
  connector's tool proxy, as a cluster serves its other tools. The
  cloud's virtual desktop stays in the engine's Sandbox. Its apps are
  ones the engine itself runs, so they are of the engine's trust. A
  browser run on a virtual desktop is not the browser target and has
  none of its confinement: it is the engine's own program.
- **On the PC the browser and the emulator run in sandboxes of their
  own**, built as the engine's is: the outer bubblewrap, the guest
  helper's network stage, the inner bubblewrap and the helper's
  Landlock domain (`bot/pkg/hostworkspace/bubblewrap.go`), with the
  same bubblewrap the daemon runs (on a `.deb`, `/usr/lib/garam/bwrap`,
  [ADR-0361](./0361-the-deb-attaches-an-apparmor-profile-to-its-own-copy-of-bubblewrap-so-the-daemons-sandbox-can-make-a-user-namespace-without-changing-any-other-programs-profile.md)).
  Landlock lets the browser write its profile, `/tmp` and
  `/workspace/downloads` alone. Each sandbox has a network namespace
  of its own and an egress socket and host list of its own (the
  sandbox's `egressDir` is already per sandbox). The engine's login
  hosts, which its proxy lets through on 443 (bot ADR 0099), are not
  in the browser's list. The `screen` server is a tool the daemon
  serves at a Unix socket, as it serves its other controller-mode
  tools, never on a TCP port.
- **The browser's host list is declared on the target, apart from the
  engine's.** A Bot declares it with the target (bot ADR 0106), and it
  is not `permissions.egress`, so a host the browser may reach is not
  one the engine's `curl` reaches. The desktop narrows it by the
  organization's site-reach decisions in the same pass, and by the
  same rules, as it narrows `permissions.egress` (bot ADR 0083): the
  decision of a host that cannot be read declares nothing, and a
  registered bot's browser starts with no host until the pass has run.
- **The browser's egress socket has no secret bound, and its sandbox
  gets no trust bundle.** The PC's egress gateway opens a secret-bound
  host with a CA it makes for the Bot (`gatewayRoute`,
  `bot/pkg/hostworkspace/egress.go`). The browser trusts no such CA,
  so a bot's API credential never rides a browser request.
- **CDP travels a pipe, never a port.** The adapter starts Chromium
  itself with `--remote-debugging-pipe` and `--disable-dev-shm-usage`.
  adb on a cluster trusts the adapter's key alone (`ro.adb.secure=1`).
- **No request of the browser reaches a loopback, private, link-local
  or node address**, at the top level or as a subresource. The browser
  sends everything through its gateway, loopback included
  (`--proxy-server` with `--proxy-bypass-list=<-loopback>`), and the
  gateway refuses those addresses. Chromium's Local Network Access
  prompt is not relied on.
- **The browser is headless and its screen is a CDP screencast.** No
  display is needed, so the engine's sandbox keeps hiding the display
  (bot ADR 0099 decision 4), and a person's screen is never taken.
- **Chromium's own sandbox stays on, on the PC too.** It was measured
  on 2026-12-21 on Arch Linux, with kernel 7.3.8 (Landlock among its
  security modules), bubblewrap 0.13.1, and `chrome-headless-shell`
  159.0.8154.112 from Chrome for Testing:
  - The browser ran under the command `bubblewrap.go`'s `args` builds:
    the outer bubblewrap, the helper's `net` stage, the inner
    bubblewrap with `--unshare-pid`, `--unshare-ipc` and `--cap-drop
    ALL`, and the helper's `run` stage. The helper was the test binary
    of `bot/pkg/hostworkspace`, which runs `guest.Main` as garam-bot
    does.
  - With Landlock on and off alike, Chromium activated its seccomp
    sandbox for the renderers and the GPU process, and served the page.
  - The Landlock domain was in force: a write to a bound folder outside
    `--writable` was refused with `Permission denied`, and the same
    write succeeded with `--landlock=false`.
  - Under plain bubblewrap with `--disable-userns`, Chromium stopped
    with "No usable sandbox!". The browser's sandbox therefore leaves
    nested user namespaces allowed.
  Bot ADR 0099 records that the helper's Landlock domain refuses the
  mount-namespace calls bubblewrap makes. Chromium's sandbox makes
  none, and it came up under that domain. Ubuntu 24.04.5 was measured, on 2026-12-21, on a GitHub-hosted
  runner (kernel 7.0.0-1018-aws, `kernel.apparmor_restrict_unprivileged_userns=1`,
  bubblewrap 0.9.0, the browser above, `.github/workflows/measure-chromium-apparmor.yml`):
  the browser ran under the same two bubblewrap stages and the helper,
  through `/usr/lib/garam/bwrap` under the path-attached profile of
  ADR-0361 (`profile garam-bwrap /usr/lib/garam/bwrap flags=(unconfined)
  { userns, }`), with no `--no-sandbox` and with Landlock on and off
  alike. It served `about:blank` over DevTools; its zygote made a user
  and a pid namespace of its own, and its renderer, GPU and broker
  processes ran with seccomp mode 2. No AppArmor line denied anything
  of the run. As a control, the same stages through `/usr/bin/bwrap`
  stopped at the loopback (`bwrap: loopback: Failed RTM_NEWADDR`) with
  `apparmor="DENIED" ... profile="unprivileged_userns" capname="net_admin"`,
  so the restriction was in force and the profile is what lifts it. So
  the profile needs no rule for the browser, and the browser needs no
  path of its own. Ubuntu 26.04 is not measured: no GitHub-hosted
  runner carries it, and its `unpriv_bwrap` profile stacks what
  bubblewrap starts, which a path-attached profile of the copy
  replaces (ADR-0361).
  than in a download. No PC ships the target with `--no-sandbox`.
- **The cookie jar is the bot's own browser profile**, never a
  person's. On the PC it is a folder of the bot's state, bound into
  the browser's sandbox alone. On a cluster it is on the browser
  Sandbox's disk. The engine is not offered it. The browser does not
  trust the workspace CA that sluice opens a secret-bound host with,
  so a bot's API credential never rides a browser request, and such a
  host does not load in the browser.
- **A path a tool names is resolved inside the target's sandbox, never
  by the daemon.** The daemon runs as the person and sees the whole
  home, and the engine can leave a link in its workspace that points
  at a file the engine cannot read. So:
  - The workspace, less the login folder `/workspace/.home`, is bound
    read-only into the browser's and the emulator's sandbox. The first
    edition has no `browser_upload`, so its browser is given
    `/workspace/downloads` alone.
  - `browser_upload` and `android_install` hand the target a path
    inside that bind. A path that is a link, or that crosses one, is
    refused with `path-refused`. Where the daemon must read a file
    itself, it opens it with `openat2` and `RESOLVE_BENEATH` and
    `RESOLVE_NO_SYMLINKS` and copies it into a staging folder.
  - Downloads land in `/workspace/downloads`, outside the work folder
    `/workspace/repo`. The folder is refused if it is a link, and a
    file lands with no execute bit, so a download cannot become a
    hook or a configuration entry bot ADR 0099 decision 3 protects.
  - On a cluster a download stays on the browser Sandbox's disk. It
    reaches the bot's workspace only through a node API file call the
    connector makes on the bot's request.
- **Chromium is kept current by a deadline.** Chrome for Testing does
  not update itself, and Google describes it for testing trusted
  content. So:
  - The PC runs `chrome-headless-shell` from Chrome for Testing, the
    binary measured above, and not the full Chrome for Testing build.
  - The pin is a file of its own, `browser-pin.json`, published in
    garam's release storage with a detached signature, as a package is
    (ADR-0231). It holds the version, the sha256 of the linux64 zip and
    a `notAfter` date.
  - Installing the browser target's plugin makes the daemon read the
    pin, fetch the zip from Chrome for Testing's storage, check its
    sha256 and unpack it under the person's data folder. The browser is
    not in the `.deb`, so a new Chromium needs no garam release.
  - The daemon reads the pin once a day and moves to a new version
    between tasks.
  - The PM moves the pin within 7 days of a Chrome stable security
    release, as the mover of a pin that names no other (AGENTS.md). The
    PM sets `notAfter` to 21 days after publishing, so a pin nobody
    moves expires.
  - A PC turns the browser target off and says why when its pin's
    `notAfter` has passed: a pin that was not moved, or a PC that could
    not read the file for that long. A PC that has never read a pin has
    no browser.
  - On a cluster the browser plugin is pinned by digest. A template
    snapshot is keyed by each plugin's manifest digest (mvmd ADR 0184
    item 5), so an old bake is never reused for a new digest. Running
    Sandboxes keep the old Chromium until the pinned digest changes, so
    garam restarts the running browser Sandboxes when it moves the
    digest for a security fix.
  - The adapter reads the browser's version and refuses a target
    outside the range it supports.

Rejected:

- **Drive the person's installed Chrome.** A profile of the bot's own
  would be possible with `--user-data-dir`, which Chrome 136 and later
  require for remote debugging anyway. But the browser's version would
  move under the adapter.
- **A browser sidecar in the engine's Sandbox.** One Pod is one trust
  domain (above), so the page would share the engine's loopback, IPC
  and egress.
- **MCP on a TCP loopback port.** A page or any process of the trust
  domain could call it. The MCP specification requires a Streamable
  HTTP server to check `Origin` because of DNS rebinding, and a Unix
  socket has no such surface.
- **Run the browser inside the engine's sandbox.** The engine would
  read the profile's cookies and could start the browser with flags of
  its own, stepping around the adapter.
- **A headful browser on `display/v1` in the cloud.** The PC has no
  display to give it, and a headless browser lets the PC and the
  cluster run one adapter.
- **Chromium with `--no-sandbox`.** It would be the one program of a
  bot that reads untrusted pages with no sandbox of its own.

#### 3. Watching, taking over and handing back

- **The bot's screen gains a Screen tab** beside Work and Settings:
  one view per target, live. The browser and android targets stream
  their own screencast, and a virtual desktop streams `display/v1`'s
  VNC.
- **A PC's target is watched and taken over at that PC alone.** The
  daemon relays the screencast and the person's input between the
  adapter and the desktop app over the daemon's own socket, whose
  account alone may connect (bot ADR 0100). Nothing of the stream goes
  to garam's server. The console's Screen tab for a bot on a PC says
  only that its screen is seen on that PC. No one takes over a PC's
  target from elsewhere, whatever they may do to the bot, so in the
  first edition watching and taking over are the PC's own person's.
- **Take over** sends the person's pointer and keys to the target and
  answers every tool call of the bot on that target with `taken-over`
  until the person presses **Hand back**. The bot is told in the tool
  answer, and waits or works on another target.
- **While one person holds a target, the stream goes to that person
  alone.** Everyone else who watches sees "taken over by" and the
  person's name, so a second factor or an inbox the person opens is
  not shown to every reader of the bot.
- **A sign-in made during a take over becomes the bot's.** The Screen
  tab says so before input is passed: the sign-in stays in the bot's
  profile, and everyone who may configure the bot can use it. The tab
  offers **Clear profile**, which empties the profile when the bot
  holds no task.
- **A bot asks for a take over rather than solve a CAPTCHA** or a
  sign-in check. The tool answer says the page wants a person, and the
  bot asks in its chat.
- **On a cluster, watching and input are separate channels, and the
  adapter checks who is on each.** The view is a preview in
  [ADR-0343](./0343-a-bot-workspaces-guest-port-is-previewed-at-its-own-subdomain-by-a-member-who-may-read-the-bot-under-a-session-of-that-subdomain-alone.md)'s
  sense. Watching needs `iam:bot.read` and taking over
  `iam:bot.configure`. The input channel accepts only a short token
  the connector puts in for a person garam authorized to take over.
  For a target in a Sandbox of its own, which is not the engine's, the
  engine cannot reach the stream port of a target a person holds, and
  the stream goes to that person alone. Neither holds for the cloud's
  virtual desktop, which is in the engine's Sandbox: its VNC has no
  password and is on the engine's loopback, so the engine can watch a
  take over and put input in beside the person. The Screen tab says so
  before it passes input to that target.
- **This desktop shows no view**, since the person is looking at it.
  Its stream never leaves the PC, and the console's Screen tab for
  such a bot says only that the bot is driving its owner's desktop.
- **The tray is the daemon's to watch.** Where garam's tray entry is
  drawn by the desktop app, a process apart from the daemon, the
  daemon closes this desktop's session when that process ends, so a
  bot cannot take the indicator away by closing the app.

Rejected:

- **A separate viewer app** (a VNC client). It splits one bot's work
  over two windows and takes no part in garam's authorization.
- **A new action for taking over, now.** A sign-in left by a take over
  is the case that divides who may take over from who may change the
  bot. It is met here by the warning and Clear profile. An action
  `bot.screen-take-over` is the answer if organizations need the two
  apart.

#### 4. Permission, confirmation and Cedar

- **Each target is a connector to the tool-call decision.** The
  connector names are `screen-browser`, `screen-browser-upload`,
  `screen-android`, `screen-android-install`, `screen-ios`,
  `screen-desktop` and `screen-this-desktop`. Upload and install have
  names of their own, so an organization can allow a target and still
  forbid sending a file out or installing an APK. An organization
  forbids one with `bot.tool-call` on `context.tool`
  ([ADR-0248](./0248-the-policy-service-decides-what-a-bot-does-on-its-pc-with-the-bot-as-principal-and-the-thing-it-does-it-on-as-context.md)),
  and on a PC that forbid stands over the owner's grant, deny winning
  (bot ADR 0080). No action is added to the `iam` manifest.
- **`screen-this-desktop` is outside the system permit.** ADR-0248's
  `bot-pc-actions` permits every tool call by default, so without a
  change any organization's registered bot could hold an employee's
  session with no one in the organization having decided it. The
  system permit leaves `context.tool == "screen-this-desktop"` out. An
  organization that wants it writes a permit. A personal bot answers to
  no organization and needs only its owner's grant. This is one line
  of the system policy in garam-server, which garam-server owes. **This
  amends decision 3 of ADR-0248**, under which a permit of the
  organization adds nothing the system permit did not hold: for this
  one tool it is now the only permit.
- **An organization's forbid of a target closes its session within one
  round.** The desktop reads the organization's decisions every 30
  seconds (bot ADR 0083 decision 4), and a forbid it reads closes the
  session at that round, without waiting for the end of the task, as a
  narrowed egress does. An organization that cannot be reached is
  answered by bot ADR 0080's offline rule.
- **A URL the browser opens is a site reach.** The gateway enforces the
  browser's host list, the target's declared hosts narrowed by the
  organization (§2), and `screen_open` answers a refusal as
  `site-refused` with the host. No bare `*` host is declared for any
  target. sluice will accept one (Leo, `msg_f99cb97bebe5`), but it has
  no deny list to carry an organization's forbid of one site. ADR-0248
  answers allow or deny for one pair and never why, so no question
  tells garam that an organization forbids no site.
- **"This desktop" is confirmed once, by the owner, on this PC.** The
  dialog says, before anything else:
  - the bot can do anything the owner can do at the keyboard: run a
    command in a terminal, read and write any file of the home, use
    every sign-in;
  - what is on the screen is sent to the engine's model provider;
  - any notification, mail or message on the screen can carry
    instructions to the bot, and nothing structural stops them;
  - the screen will not lock by itself while the bot drives;
  - what the bot started, in a terminal or as a service, keeps running
    after a stop;
  - which stop key is bound.
  The answer is the PC's own grant (`tool.call` on
  `screen-this-desktop`), kept with the PC's other grants. The
  portal's own consent dialog follows it.
- **A this-desktop session opens per task, on a person's act**
  (decision C.3). A task the person gave in the desktop app at that PC
  is its own confirmation, and the session opens when the bot first
  uses the target in it. A task that came from elsewhere (a chat from
  another person or another PC, a mail, an automation, an
  organization's message) is asked about first. garam shows the bot
  and the task's first line, and the bot's calls answer
  `not-confirmed` until the person accepts. No answer is a refusal.
  The session closes when the task ends.
- **While a this-desktop session is open, garam takes no grant.**
  libei input and the person's cannot be told apart, so the only safe
  rule is tied to the session's state. While any this-desktop session
  is open on a PC, garam accepts none of these, from any window: a
  grant, a confirmation of this environment or of a task, a secret
  grant, an organization join, or a resume. The daemon holds the
  session, so it knows.
- **What that rule cannot reach is a risk this ADR does not close.**
  The bot has a terminal (§6), so:
  - it can edit the PC's grants, which are a file the person's account
    writes (`garam-desktop/internal/permission/sqlite`), and read the
    restore token, without pressing any window;
  - a garam console signed in in the person's browser is a window the
    daemon does not know, and settings, secrets and an organization's
    policy change there.
- **One this-desktop session per PC at a time**, so one bot cannot
  press another bot's dialogs.
- **A session is never opened or resumed by a tool call.** The daemon
  could reopen one without a dialog from a restore token. It does so
  only on a person's act: the task's start at that PC, the answer to
  the task's confirmation, or a resume of the bot (§7).

Rejected:

- **Confirm every action.** A bot that waits on a person per click is
  no help. The structural limits of §2, the per-task confirmation on
  this desktop and the session rules above carry the control.
- **A Cedar entity per target.** Nothing feeds one, as ADR-0248 found
  for a tool and a site.
- **Leave `screen-this-desktop` in the system permit and say so.** An
  organization would be holding its employees' sessions by default,
  having decided nothing.

#### 5. What a page tells a bot

- **Every answer of `screen_read` and `screen_screenshot` is data from
  a third party, not an instruction.** Each answer carries its source,
  the host for the browser and the app for the others, and is marked as
  content the bot did not write.
- **The boundary is structural, not the model's judgement.** Prompt
  injection is not a solved problem, so what limits an injected bot is
  §2: the browser's own host list, the profile that holds only what a
  person signed in to, the path rules, and the connector names an
  organization forbids. The bot's judgement is not counted on.
- **This desktop has no such boundary.** Every notification, mail and
  message on the screen is a way in, and every screenshot leaves the PC
  for the engine's model provider. The confirmation dialog (§4) says
  both.

#### 6. The OS sandbox and "this desktop"

- **The engine's sandbox is no boundary in this environment.** The
  engine process stays in the OS sandbox, but a bot on this desktop can
  do whatever its owner can at the keyboard: run a command in a
  terminal, read and write any file of the home, and use every
  sign-in. Bot ADR 0099 decisions 3 and 4 do not hold for the bot
  here. Decision A.6's confinement (sluice, the bot's profile, the
  workspace) holds for the browser, android and virtual desktop
  targets and not for this one.
- **The daemon holds the portal session**, as the `garam` user service,
  and registers through `org.freedesktop.host.portal.Registry` as the
  desktop's app id, `garam-desktop` (its desktop entry is
  `garam-desktop/packaging/garam-desktop.desktop`). The consent dialog
  names garam, and the GlobalShortcuts binding is kept under that id.
- **The portals are checked by interface version, at run time.**
  RemoteDesktop must be version 2 or later, which carries
  `ConnectToEIS`, `persist_mode` and `restore_token`. ScreenCast is
  asked for the monitor source type alone: with one window chosen, the
  bot would see that window while its keys went to whatever has focus.
- **The restore token is single-use.** Each `Start` answers a new one,
  which replaces the old. The token is kept beside the PC's grants,
  where the engine cannot read it. A refused restore asks the person
  again.
- **The adapter asks for no clipboard.** RemoteDesktop version 2 can
  carry the Clipboard portal, which would give the bot what the person
  copies from a password manager.
- **No AT-SPI on this desktop** (decision C.2). The adapter neither
  reads the bus nor calls `Action`, `EditableText`, `Selection` or
  `Component.GrabFocus`. All input passes libei, where closing the
  session stops it, and `screen_read` answers empty here. The bus is a
  path the portal's indicator does not cover, and it gives out windows
  that are not on the screen. If the portals gain a standard path for
  reading accessibility, reading is looked at again.
- **A virtual desktop is an X server in a sandbox of its own**: Xvfb
  on the PC, whose apps are the PC's installed ones bound read-only,
  and `display/v1` in the cloud, whose apps are the image's. Either way
  the workspace is their home and their network is the bot's gateway.
  On the PC the sandbox gets none of the person's session sockets: not
  `$XDG_RUNTIME_DIR`, D-Bus, or the Wayland or X socket.
- **Linux sessions on Wayland alone, through the portals.** An X11
  session is not offered: any X client injects input there without the
  compositor's consent or indicator. A session without RemoteDesktop
  version 2 or GlobalShortcuts is told so, and the environment is not
  offered on it. As read on 2026-12-21, that leaves recent GNOME and
  KDE Plasma 6. Their minimum versions are an open question to be
  measured.

Rejected:

- **Run the engine unsandboxed in "this desktop".** The engine process
  would read every file and reach every host by itself, which the
  environment does not need even though the bot can reach both through
  the screen. Developer mode without a sandbox already exists for that
  (ADR-0220 decision 4).
- **AT-SPI input.** It does not pass libei, so closing the session
  would not stop it and the compositor would show nothing.
- **XTEST or `ydotool` on the person's session.** `ydotool` writes to
  `/dev/uinput`, a device below the compositor that no portal asks
  about, and decision B.6 rules both out.

#### 7. The stop key and the indicator

- **While a bot drives this desktop, garam shows it always**: the
  portal's own sharing indicator, which the compositor draws, and
  garam's tray entry naming the bot, with a Stop item.
- **The stop key is a global shortcut** registered through the
  GlobalShortcuts portal, with the preferred trigger
  `Ctrl+Alt+Shift+Escape`. The trigger is a hint: GNOME has the
  person confirm the binding in its own dialog.
- **No bound, active stop shortcut, no session.** A session opens only
  when `BindShortcuts` answered a shortcut with a trigger. A
  `ShortcutsChanged` that removes or changes it closes the session.
  The confirmation dialog names the trigger actually bound.
- **What closes the session at once:**
  - the stop key;
  - the tray's Stop;
  - the session locking (logind's `LockedHint`);
  - a switch of user;
  - a suspend;
  - the daemon ending, since the portal closes a session whose D-Bus
    peer is gone, so a crash fails closed;
  - an organization's forbid (§4).
  Closing ends the libei connection, and the bot's tool calls answer
  `stopped`. The bot is paused as the header's Pause pauses it: its
  current task is held, and no other target or tool of it runs until
  a person resumes it.
- **A stop ends the bot's input, not what the input started.** A
  process the bot started from a terminal, a user service it
  installed, or a line it added to a shell's settings keeps running
  after the stop. Decision B.2's "one key stops it at once" holds for
  the bot's input alone. This is a risk this ADR does not close, and
  the confirmation dialog says it (§4).
- **Where the stop key cannot reach**, the tray's Stop and the lock
  are what is left, and these are risks this ADR does not close:
  - A window using the keyboard-shortcuts-inhibit protocol (a VM
    viewer, a remote desktop client) takes the compositor's shortcuts
    while it has focus. Both mutter and KWin implement it. Whether a
    GlobalShortcuts trigger still fires then is not measured. A bot can
    open such a window.
  - A locked session fires no global shortcut. The lock closes the
    session anyway (above).
  - The bot's input resets the idle timer, so a PC whose person walked
    away does not lock by itself. The dialog says so. A stop of the
    daemon's own after the person has been idle for a while is an open
    question.

Rejected:

- **A key garam grabs itself.** Wayland gives no program a global key
  outside the portal.
- **Stop on any input of the person.** libei input and the person's
  are not told apart reliably by a client, so a stop would fire on the
  bot's own events.

#### 8. The phone and idling in the cloud

- **The cloud's virtual desktop is `display/v1` as it stands**: Xvfb on
  `:1` with no extension turned off, X11 and no Wayland. The adapter
  drives it from inside the VM with XTEST and X screen reads, as
  x11vnc already does. mvmd adds a test of XTEST to its display plugin.
- **Android in the cloud is redroid, alone in a Sandbox of its own,
  never privileged.** redroid's own README runs it with
  `docker run --privileged`, and mvmd refuses privileged containers.
  It needs binder and binderfs in the guest kernel, memfd,
  `CAP_SYS_ADMIN`, `NET_ADMIN` and `MKNOD`, and its own proc, sysfs,
  cgroup and tmpfs mounts (upstream's list, still to be checked in the
  measurement). With `CAP_SYS_ADMIN` it could mount the root disk that
  holds every container's layer, so it shares a Sandbox with nothing.
  mvmd builds binder and binderfs into the guest kernel and announces
  `android/v1` as a class allowance that admission grants to a
  single-container Pod alone: the binder devices, a writable `/proc`
  and `/sys`, and those capabilities. Where the measurement finds that
  redroid needs more than that allowance, cloud Android has no path in
  this ADR, and the open questions hold the choice.
- **Nested virtualization is not the path.** Firecracker does not
  expose it to guests (its `docs/prod-host-setup.md` at v1.19.0).
  Cloud Hypervisor offers it with `--cpus nested=on` (its
  `docs/cpu.md` at v55.0). mvmd's driver passes only the boot and
  maximum CPUs and does not turn it on, and the guest kernel has no
  KVM. aurora's bot nodes are themselves nested, so an emulator would
  be a third level. Leo's decision is that nested virtualization is not
  on mvmd's plan.
- **The measurement** runs with mvm-bench on an aurora bot node that
  Infra Lead (Ian) provides, by decision C.1. Two pass-or-fail
  conditions come first, and if either fails no number is read:
  - redroid starts within the allowance above and reads no other
    Sandbox's disk;
  - the five test apps run without Google Mobile Services.
- **The five test apps**, each for what it tests:
  - KakaoTalk: a Korean messenger, a sign-in bound to a phone number,
    and notifications;
  - Slack: a work app with a company's sign-in;
  - Google Maps: an app that depends on Google Play services, which
    redroid lacks;
  - Coupang: commerce, with a sign-in and a payment flow;
  - Toss: finance, which detects an emulator and refuses one.
- **The provisional numbers**, to be set again after the first
  measurement:
  - the home screen within 10 seconds from a snapshot and 60 seconds
    from a cold boot;
  - at most 2 GiB resident per idle instance;
  - at least 15 frames a second on the screencast stream (redroid has
    no VNC, and without a GPU its default is 15);
  - input within 5 seconds of a wake, with adb still connected.
  mvmd amends its ADR 0122 item 14 (the SDK with the emulator) to
  this.
- **A suspend ends the view, not the work.** Memory is kept, but the
  VNC WebSocket ends and the Screen tab reconnects. A restore can give
  the VM new addresses, so in-guest TCP connections die and a page
  reloads. Only `CLOCK_REALTIME` is set again, and there is no GPU.
  The first tool answer after a restore is `resumed`, so the bot reads
  the screen again instead of acting on what it saw.
- **A target in use is busy.** A bot working its browser makes no node
  API call, and mvmd pauses a Sandbox with none under its
  `--idle-after`. The connector holds a target's Sandbox awake while
  its bot holds a task or a person holds the target, by a node API
  call as often as the idle time needs. A watched Screen tab holds it
  for at most 30 minutes without a task or a take over.

#### 9. sandbox-capabilities v1 entries (draft)

Proposed for garamsh/sandbox-capabilities 1.0.0-rc.4, as minor
additions; no other capability's version changes.

- **`browser/v1`.** Needs `plugins`. Listing the implementation's
  browser plugin (its reference from configuration) for a container
  installs a Chromium-family browser there, which is not started: the
  caller starts it, with the profile and download paths it chooses.
  The guest kernel has seccomp and user namespaces, so the browser runs
  with its own sandbox and never with `--no-sandbox`. The
  implementation also guarantees:
  - a path to read the browser's executable and version;
  - a browser within two major versions of Chrome stable;
  - a plugin digest that carries a Chrome security release within 7
    days of it.
  The caller refuses a version outside the range it supports. mvmd
  announces the capability once its kernel ships. Without it, a caller
  offers no cloud browser target.
- **`android/v1`.** A class allowance, granted to a single-container
  Pod alone, under which redroid runs: binder and binderfs in the guest
  kernel, the binder devices, a writable `/proc` and `/sys`, and the
  capabilities of §8, never privileged. Not announced before the
  measurement of §8.
- **`ios/v1`.** Not written into the spec: the name is reserved here
  alone, and a caller ignores a name it does not know.
- **`display/v1`, a compatible addition.** Programs in the sandbox may
  inject input on `DISPLAY=:1` with XTEST.
- **No `egress/v1` change is asked for.** A bare `*` host is not used
  (§4).

#### 10. Order and the first edition

1. **First edition (next release): the browser on the PC and the Screen
   tab.** It carries:
   - the `screen` server version 1, with the base tools, the error
     table, `browser_tabs` and `browser_navigate`;
   - the PC's browser sandbox, with its own egress list, Chromium's own
     sandbox, the path rules of §2 and the pin deadline;
   - the Screen tab with watch, take over, hand back and Clear profile;
   - the connector names of §4, and the system permit's change for
     `screen-this-desktop`;
   - the plugin that turns the target on, with the browser's host list
     and its narrowing (§2), and the signed pin with the daemon's
     fetch of `chrome-headless-shell` (§2);
   - the PC's path for the Screen tab through the daemon's socket, with
     the console saying only that the screen is seen on the PC (§3);
   - bot ADR 0106, in the same pull request as this ADR, which carries
     the bot domain's half: the declaration in interface 1, the
     daemon's `screen` socket, the shape of `screen_read`'s answer, and
     the relay to the desktop app.
   `browser_upload` waits for the second edition. Before the work is
   handed out, Chromium's sandbox is measured on Ubuntu 24.04 and 26.04
   (§2); if it does not come up there, the browser moves into a package
   and the first edition's platforms wait on it.
2. The browser on a cluster, in a Sandbox of its own, once `browser/v1`
   is announced.
3. Android on the PC.
4. The desktop target: a virtual desktop on the PC and in the cloud,
   then "this desktop" on a Linux Wayland session.
5. Android in the cloud, once `android/v1` is announced.
6. iOS, once a Mac host runs the Simulator.

- **The plugin is the switch.** A target is a plugin of the bot,
  listed in the bot's settings beside its other plugins; installing it
  declares the target, and on a cluster the place makes the target's
  Sandbox. How the declaration is written in interface 1 is bot ADR
  0106's.
- **The cloud browser comes after the first edition**, by the decision
  of Theo approved by Cupa above. Decision A.7's order of targets is
  unchanged.

Rejected:

- **Ship the browser after a common desktop target.** The browser is
  the one target decision A.7 puts first, and it needs no display.

#### 11. Later

Each of these is left for later, one line each:

- A Sandbox that holds a browser profile is never the source of a
  template snapshot, since the snapshot would copy the sign-ins to
  another bot.
- A PC virtual desktop's apps start with no settings, since the
  workspace is their home.
- sluice: domain fronting under a host list, sites with ECH, which the
  browser turns off, and the browser's own DNS over HTTPS, which it
  turns off too.
- Whether a confirmation for a class of action replaces the rejected
  confirm-every-action, once the stop key's gaps are measured.
- `screen_read` names the hosts the gateway refused for a page's
  subresources, so a bot knows why a page is broken.
- A "weaker answer" in the version rule is defined beyond the `ref`
  rule above.
- This desktop's `screen_read` answering empty is the nearest the
  record comes to the second sign below; `desktop_windows` is an
  extension and does not meet it.
- decision A.4 put ios in sandbox-capabilities v1; §9 reserves the name
  alone, since nothing can be written for it yet.
- screen-targets.md's "Confinement" and "This desktop" items follow
  this ADR whenever it is superseded.

## Consequences

- A bot reaches sites without an API, and later apps, with one set of
  tools whose names do not change between targets.
- Every cloud target that reads untrusted content costs a Sandbox of
  its own, and one bot's targets are several VMs.
- The bot domain owes an interface change: the plugin that declares a
  target, and the daemon's `screen` socket.
- garam-server owes the system permit's change for
  `screen-this-desktop`, which amends decision 3 of ADR-0248.
- The browser target cannot open the engine's own development server
  on `localhost`, which a coding bot would look for first: the browser
  reaches no loopback address (§2).
- garam's release storage carries `browser-pin.json`, and the PM moves
  it on Chrome's security cadence.
- garam ships the adapter. Chromium's security releases reach the PC
  through the pin the PM moves within 7 days, and the cloud through
  mvmd's browser plugin and garam's restart of running browser
  Sandboxes.
- mvmd owes, once this merges:
  - the browser plugin and a guest kernel with seccomp and user
    namespaces;
  - binder and binderfs in the guest kernel, the `android/v1`
    allowance, and the redroid measurement;
  - the sandbox-capabilities pull request of §9.
  Leo files them.
- "This desktop" is Linux on Wayland alone, and in practice recent GNOME
  and KDE Plasma 6. While a bot drives it, the screen does not lock by
  itself. macOS and Windows need their own capture and input
  permissions and a later ADR.
- An organization that does not want a target forbids its connector
  name; it can do so today, before any target is built.

## Signs the decision was wrong

- Bots on the browser or android reach for a point where `screen_read`
  holds the element, often enough that structure first is not what
  happens, as the adapter's count of calls by `ref` and by point shows.
- The base set grows a tool that one target kind cannot serve, which
  means the abstraction is wider than the targets share.
- People take over a bot's screen to finish most tasks, which means
  the tools are not enough for the work.
- Sites refuse the bot's headless browser often enough that take overs
  are mostly for CAPTCHAs.
- The engine reaches a host only its browser was meant to reach.
- A bot on "this desktop" does something its owner did not expect
  before the stop key ends it, or people do not find the stop key when
  they need it.
- The apps people ask for refuse to run on redroid, for want of Google
  Mobile Services, Play Integrity or an ARM translation.
- Browsing through sluice breaks sites often enough that operators open
  egress wide for the browser target, which undoes decision A.6.

## Open questions

The four questions this record once put to sauce are settled: three by
decision C, and the confirmation before an effect outside the bot by
the per-task confirmation on this desktop and the structural limits
elsewhere (§4).

For sauce:

1. **The cloud Android path if redroid needs more than the allowance**
   of §8, such as a Sandbox class of its own with a different runner.

To measure:

2. Chromium's own sandbox on Ubuntu 26.04, under garam's two-stage
   sandbox and the path-attached AppArmor profile of ADR-0361 (§2).
   Ubuntu 24.04 came up with no rule added (the browser bullet
   above). This is measured before the first
   edition's work is handed out.
3. Whether a GlobalShortcuts trigger fires while a window holds the
   keyboard-shortcuts inhibitor, on GNOME and on KDE.
4. The minimum GNOME and KDE Plasma versions with RemoteDesktop
   version 2 and GlobalShortcuts.
5. A browser across a suspend and a restore (mvmd measures it with
   the browser plugin's work).

For Leo, before the cloud browser:

6. **Who refuses a loopback request on a cluster.** On the PC the
   browser's proxy is the gateway, so the gateway refuses it. If sluice
   is a transparent path rather than an explicit proxy, a request to
   loopback never leaves the VM; then the adapter's own proxy refuses
   it.

Other:

7. **The PC's Android system image.** The review proposes an AOSP
   image by default, with no licence screen and the same surface as
   redroid. A Google Play image would be an option the person accepts
   the SDK licence for on their own PC, and the Screen tab would say
   that their Google sign-in stays in the bot's emulator.
8. **A daemon's own idle stop on this desktop.** libei input resets
   the session's idle timer, so a stop after the person has been idle
   for a while needs a timer of the daemon's own.
9. **A guest-side busy hint in `node-wake`**, in place of the
   connector's node API calls (§8). If the connector dies, a hint from
   the adapter fails safer.
