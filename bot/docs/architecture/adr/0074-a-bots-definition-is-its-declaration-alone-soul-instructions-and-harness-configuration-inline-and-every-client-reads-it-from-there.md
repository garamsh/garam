# ADR 0074: A Bot's definition is its declaration alone, its SOUL, instructions and harness configuration inline, and every client reads it from there

> Status: accepted; fills ADR 0059 decision 4's definition (garam-bot#1450 item 2)
> Date: 2026-12-12

## Context

- ADR 0059 decision 4 writes a Bot's definition into its home at every task's start from interface 2's `home` member, and says the owner changes the definition by changing the declaration. `home` has `soul`, `instructions` and `config`, but the declaration has only `persona.instructions`, so `internal/bot` sends `home.instructions` alone: no Bot has a `SOUL.md` or harness configuration (garam#2671).
- The desktop app keeps a second copy. Its hub stores a bot participant's SOUL (garam ADR-0219 decision 6) and declares `persona.instructions` as that SOUL followed by a fixed note on memory and hand-off (ADR-0226). The Bots screen edits `persona.instructions` through the place, so after an edit the hub's SOUL and the declaration differ, and the owner edits the app's note as if it were their own text (garam#2541).
- garam-bot#2680 found that `HomeConfigRoots` are the claude harness's, and left open what an ACP harness (codex, opencode) is given.
- A participant is a bot or a person alike, and later releases put a Bot under an organization, with accounts and a policy service between it and its owner. Whatever holds the definition has to be the thing those later layers already govern.

## Decision

1. **The declaration is the one source of a Bot's definition.** `spec.persona` holds it whole, and the place's copy is the only one that is the Bot's:
   - `role`, a few words, as now;
   - `soul`, new: the Bot's identity and way of working, text the owner writes, at most 64 KiB of UTF-8 with no control character but tab, line feed and carriage return. The adapter writes it as `SOUL.md`;
   - `instructions`, as now: standing instructions, at most 64 Ki characters, so at most 256 KiB of UTF-8, written as `INSTRUCTIONS.md`;
   - `config`, new: files of the declared harness's own configuration, each a `path` relative to the harness's configuration folder and its `content`. At most 64 files, each path at most 256 characters of clean relative components that start with no `.`, each content at most 64 KiB of UTF-8 with no control character but tab, line feed and carriage return, and all contents together at most 192 KiB of UTF-8. Paths are unique. The bounds of the new fields are bytes, since what they bound is a body; each also keeps a bound in characters for the API server's estimate of a rule's cost. `instructions` keeps its bound in characters, which a byte bound would tighten for Bots already admitted.
2. **Inline in the declaration**, not a reference to another object or a path in the Bot's repository. The declaration is the object the place admits, owns and (at an organization) governs, so what changes the Bot's identity passes through the same admission, ownership and audit as what changes its permissions. The bounds keep the session spec that carries the definition under the adapter's 1 MiB body. `internal/bot` encodes it without HTML escaping, so JSON makes a string of the new fields at most twice its UTF-8 (a quote, a backslash, U+2028 and U+2029; the control characters that would take six bytes are refused). Worst cases: `instructions` 384 KiB (64 Ki control characters at six bytes each), `soul` 128 KiB, `config` 384 KiB and its paths 16 KiB, 912 KiB together, leaving the rest of the spec more than 100 KiB. The declaration itself reaches the daemon in a body of at most 1 MiB (`MaxBody`, T-7), so one that does not fit is refused at admission rather than admitted and failed later; the same 912 KiB stays under an etcd object's 1.5 MiB.
3. **The daemon reads it, and nothing else does.** `internal/bot` fills interface 2's `home` from the Bot spec it already holds: `soul` from `persona.soul`, `instructions` from `persona.instructions`, `config` from `persona.config`, at every session it opens, so a changed declaration reaches the next task through the restart a changed spec already causes. The operator's controller copies the spec as it does now and reads none of it. Admission checks a config path's form alone, not the declared harness's roots, which are the adapter's (HOME-1) and differ by harness and release; a path the harness's adapter does not take is refused by the session's check, and the Bot reports the failure, as any spec the adapter refuses. An adapter before interface 2's release 0.9.0 has no home: it is given the SOUL ahead of the instructions, and a Bot that declares `config` opens no session there, since it would run without its files. The fields are the declaration's release 0.9.0 (DEF-1, DEF-2).
4. **Config is the declared harness's own, untranslated.** A path names a file in the configuration folder of the harness `agent.harness` names, in that harness's format. For `claude-code` the roots are `HomeConfigRoots` (`settings.json`, `CLAUDE.md`, `skills/`, `agents/`, `commands/`). Each adapter that carries `home` names its harness's roots and its folder: for the ACP adapter, a root list and a folder per profile (`CODEX_HOME` for codex, opencode's configuration folder for opencode), excluding any file the adapter writes itself to reach the model gateway. Codex's roots are `AGENTS.md`, `prompts/` and `skills/` in `CODEX_HOME`, and opencode's are `agents/` and `commands/` in `OPENCODE_CONFIG_DIR`, each in the session's own folder beside the gateway's configuration (garam#2686). An adapter that carries `home` and writes no configuration for its harness MUST refuse a non-empty `config` with 400 `invalid` rather than drop it. Changing a Bot's harness keeps its `config`, which the new harness's adapter refuses until the owner replaces it.
5. **A client follows the declaration and keeps no copy.** The desktop hub holds a bot participant's identity, its identifier, kind, name, role, look and where its work runs, and not its SOUL. It writes the owner's SOUL as `persona.soul` when it creates the Bot, with leading and trailing white space removed, as it did before inside `persona.instructions`, so the SOUL read back is the trimmed text, and reads and writes it through the place (`Describe`, `UpdateBot`) after that. Repair, a move to another PC and a re-creation declare from the kept declaration or the place, never from a hub copy.
6. **The app's note is the app's, apart from the owner's text.** The desktop app's memory and hand-off note (garam ADR-0219 decision 6, ADR-0226) is the Bot's `persona.instructions`, which the app writes at creation and keeps on every update; the owner edits `persona.soul` alone. The note reaches the harness as `INSTRUCTIONS.md`, beside the adapter's own memory guidance (ADR 0059 decision 5), and never mixes with what the owner wrote. A Bot the app declared before this decision, whose `persona.instructions` is its SOUL followed by the note and whose `persona.soul` is empty, is read as the two apart, and its next save writes them apart.

## Consequences

- `SOUL.md` exists for every Bot whose declaration names a SOUL, and the harness's configuration is the declared one at every task's start (ADR 0059 decision 4).
- The owner's text and the app's note change apart: a change of the note in a later app is written on the Bot's next save, not on the owner's text.
- An owner who edits the declaration by hand edits the same `soul` the app does; neither overwrites the other's field.
- A Bot's whole definition is bounded and travels in one object; a definition past the bounds, as a large skill set, has no home in the declaration.
- Changing a Bot's harness with a non-empty `config` stops it at its next session until the config is replaced.
- The hub's stored SOUL goes; its value is in each Bot's declaration already, as the prefix of `persona.instructions` or as `persona.soul`.

## Rejected

- **The hub's SOUL as the source, the place's derived from it.** The hub is one client of one PC; a Bot declared by hand, by the operator or by an organization has no hub row, and a move to another PC would carry a copy the place does not govern.
- **A binding that writes both.** Two copies need a rule for which wins after a partial write, which is the question this decision removes.
- **References to a ConfigMap or Secret** (garam-bot#2680 option 2). The place's declared store has no such kinds, a second object would be admitted, owned and deleted apart from the Bot, and a SOUL is not a secret.
- **A path in the Bot's repository** (option 3). The repository is in the home the Bot writes, so the Bot could change its own SOUL, which ADR 0059 decision 4 forbids.
- **Mapping the claude roots onto an ACP harness** (option b as a mapping). `CLAUDE.md` and `settings.json` have no exact counterpart in codex's or opencode's format, so a translation would silently change their meaning; naming the declared harness's own files keeps them exact.
- **No configuration for ACP harnesses** (option a). It would leave codex and opencode Bots without the skills and settings the declaration names, with nothing telling the owner.
- **Keeping the note inside the owner's text.** The owner edits or deletes it unknowingly, and a later app cannot change it without rewriting the owner's text.

## Signs the decision was wrong

- Owners need a definition larger than the bounds, as with a large skill set.
- Owners keep per-harness copies of the same skills and ask for a translation between harnesses.
- An organization's policy needs to govern a Bot's SOUL apart from its permissions.
- A client needs the SOUL while the place is unreachable.
