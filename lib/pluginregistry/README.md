# lib/pluginregistry

Reads a workspace plugin's versions from its OCI registry, for the screen
that installs plugins on an organization's bot (garam#3002, garam-bot ADR
0098). A plugin is a devcontainer Feature built by MICA into an OCI
artifact (mvmd ADR 0122): its config blob carries the Feature's id,
version and option schema.

- `Registry.Versions` lists a repository's tags (`tags/list`) and reads
  each tag's manifest and config blob, newest version first. A tag whose
  manifest is not a plugin, such as a signature's, is left out. A plugin is
  one under MICA's media types (`application/vnd.garam.mica.plugin.v1` and
  its config type), which `ArtifactType` and `MediaTypeConfig` name for
  whoever writes one, or under the `mvmd` ones registries already hold,
  which are only read. MICA admits its own names alone, so a listed `mvmd`
  plugin is built and pushed again before a MICA cluster runs it.
- `Registry.Resolve` reads one tag, so the bot's declaration pins its
  digest when it is saved.
- `Cache` keeps a read for a few minutes and answers the last read,
  marked stale, where the registry cannot be reached.
- `Defaults` is garam's list (`defaults.json`): node, python, go, rust,
  and docker and display, which the template image holds and which are
  shown as included. The registry the defaults are published under is a
  setting of the caller, `Default.Repository(prefix)`.

`PublicClient` is the HTTP client a server hands `Options.HTTPClient`
(and what a `Registry` without one uses): a registry is named by a
member, so every connection, a redirect's and a token service's
included, goes to a public address alone, as
`bot/api/publicaddr` decides for a workspace's egress and the tool proxy
too, checked on the address the dial resolved, and a redirect to a plain http address is refused.

It pulls no layer and verifies no signature; mvmd does both. Run
`make -C lib/pluginregistry ci`.
