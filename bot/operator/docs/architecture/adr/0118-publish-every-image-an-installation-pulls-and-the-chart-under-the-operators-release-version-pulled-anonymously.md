# ADR 0118: Publish every image an installation pulls, and the chart, under the operator's release version, pulled anonymously

> Status: accepted; carries out ADR 0114 decision 8
> Date: 2026-12-18

Decided for garamsh/garam#3040.

## Context

- ADR 0114 decision 8 has organizations pull the images and the chart
  from `registry.garam.sh`, and left to #3040 how: which images, the
  chart's address and version, and whether a pull needs a credential.
- `operator-release.yml` published the manager's, the connector's and
  the tool proxy's images to the configured registry (root ADR 0232),
  but not the chart, and not the bot images the chart also names:
  `images.runtime` (`garam/bot/runtime`), `images.workspaceHelper`
  (`garam/bot/workspacefile`) and `images.agents.claude-code`
  (`garam/bot/claude-code`). `bot-release.yml` publishes those three
  on a `bot/v*` tag of its own, under a version of its own, and no
  such tag exists. An organization could not install from the registry
  alone.
- The release workflow wrote the digests a deployment pins only to
  the run's step summary, one line per image, with no notes naming
  the chart or how to install from them.
- Releases go out on garam.sh, not GitHub Releases (discussion #10
  §1-1), so the workflow must not create a GitHub release.
- `garamsh/garam` is public: every image is built from source anyone
  can read, and none holds a credential (`delivery.md`).

## Decision

1. **One operator release publishes every image an installation
   pulls, under the operator's version.** `operator-release.yml`
   builds the operator's three images and, through `make build-images`
   in `bot/`, the bot's, and pushes the manager, connector and tool
   proxy to `garam/bot/operator-<image>` and the runtime, workspace
   helper and Claude Code workspace to `garam/bot/<image>`, each
   tagged with the release's version. So one version names everything
   one installation runs, and the chart's `images` come from one list.
2. **The chart is published as an OCI chart,
   `<registry>/garam/charts/garam-connector:<version>`**, beside the
   images, with its `version` and `appVersion` both the release's.
   `Chart.yaml`'s own version is the source's and is not what is
   published. `make chart-publish` packages and pushes it, and checks
   the digest helm reports against the one the registry answers.
   `make verify-image-ref` accepts that repository only for a release
   version in the release run for that version: a chart has no
   development form.
3. **Nothing is pushed until every reference is free.** Before the
   first push, the workflow asks the registry for the version's tag in
   every repository, the chart's included, and goes on only on an
   answer that the tag does not exist (root ADR 0232 decision 3). A
   `bot/v` release that already took the same name in a bot
   repository stops the run with nothing published.
4. **The workflow writes the release notes, and they list every
   reference** as `<repository>:<tag>@sha256:<digest>`, the chart's
   included, each read back from the registry, with the `helm
   install` that takes them. It writes them to the run's summary and
   uploads them as the run's artifact `release-notes`, and creates no
   GitHub release.
5. **A cluster pulls anonymously.** The registry serves
   `garam/bot/operator-*`, the three bot repositories above and
   `garam/charts/garam-connector` to anyone who asks, and the chart
   carries no `imagePullSecrets`. The bytes are public source built in
   the open, so a pull credential would gate nothing secret, while
   every organization would have to be issued one and every Bot and
   workspace namespace given a Secret.

## Alternatives rejected

- **A credential garam issues, given to the chart as
  `imagePullSecrets`.** It needs the Secret in the release namespace,
  in every watched namespace before a Bot's Pod starts and in the
  workspace namespace the chart renders, which the manager could only
  write with rights on Secrets it does not hold (`delivery.md`). That
  cost buys nothing while the source is public.
- **Reference the bot images from a `bot/v` release.** No such release
  exists, its version is not the operator's, and a release's notes
  would then name images it never published or read back.

## Consequences

- The registry's anonymous read on those repositories is the
  registry's setting, `garamsh/aurora`'s; until it is on, a pull
  without a login is refused.
- A `bot/v0.1.0` tag would collide with the operator's `0.1.0` in the
  three bot repositories; whichever comes second is refused before it
  pushes anything.
- The notes live in the run: its summary, and the `release-notes`
  artifact GitHub keeps for 90 days and serves only to a signed-in
  account. Putting them where an organization reads them, on
  garam.sh, is not decided here.
- An organization that mirrors the images into a private registry
  gives its nodes the pull credential, in the kubelet's own registry
  configuration; the chart carries none.

## Signs the decision was wrong

- An image comes to carry something an organization must not read
  without an agreement with garam.
- The bot images need to move on a schedule the operator's releases
  do not keep.
