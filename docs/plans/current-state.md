# Current State

What neither the roadmap, the ADRs, nor the issue tracker records. The
plan lives in [roadmap.md](./roadmap.md); shipped work is in the git
log and the closed issues; open work is `gh issue list`. Do not mirror
them here — this file went stale twice doing exactly that (#65).

The standing deferrals and corrections of the server (its policy
documents, its integration suite, its dev databases) moved with it to
garam-server
([ADR-0334](../architecture/adr/0334-garam-is-the-public-repository-of-what-runs-on-a-users-side-and-garam-server-takes-it-by-version.md)).

## Known corrections applied

Why the code looks the way it does where the history alone would
mislead.

- The module path is `github.com/garamsh/garam`. It spent a period
  under an interim name and was renamed back (#96); the name is uniform
  across the module paths, the `GARAM_*` variables and the `garam`
  package and command.
- "Agent" is the harness and "bot" is what garam runs with it
  ([ADR-0179](../architecture/adr/0179-garam-renames-agent-to-bot-and-agent-means-the-harness.md)).
  A name that still says agent for a bot is one the rename has not
  reached yet, not a second concept; [ui-words.md](../architecture/ui-words.md)
  lists the words a screen shows.
