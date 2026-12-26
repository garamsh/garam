# ADR 0136: Claude Code Bots go on with the next account at a usage limit until the person turns it off

> Status: accepted
> Date: 2026-12-27

It replaces, for `claude-code` alone, the default of ADR 0114's decision 5: the switch is each engine's own, and Claude Code's is on until turned off. The rest of that decision holds.

## Context

- ADR 0114 had one switch for every engine, off until the person turned it on.
- A person who keeps two Claude subscriptions adds the second to go on with it. A Bot that waits out a limit beside an account that could answer surprises them.
- A daemon before this decision wrote the switch only where it was on. Its "off" reads the same whether the person never touched it or turned it off again.

## Decision

1. **Claude Code's switch is on until turned off.** It moves a Bot only at a usage limit and only between accounts of one kind. On by default it moves between subscriptions alone; where the person turned it on, between paid keys too, as before. No switch moves between accounts of another kind. None moves to or from a Claude Console account, as ADR 0137's decision 7 has it.
2. **Every other engine's switch is off until turned on,** as before, and the app asks before it turns Codex's on.
3. **The daemon keeps each switch as on, off or absent,** writes on or off, and keeps whether the person turned Claude's on, which an older record's "on" says and the app's settling does not. Claude's is on where there is no record at all. A record that says neither is unknown whatever engines it names, since the one switch was of every engine. A record that cannot be read turns no switch on and leaves none for the app to settle.
4. **A record of an older daemon that does not say is unknown,** and no Bot goes on by it. The app settles it once as it starts: off where this PC marked that the person was asked to turn the old switch on, and on where it did not. It writes with "only where unset", so the answer undoes no choice made meanwhile.
5. **`auto`, the field an older daemon reads, is written true only where the person turned Claude's switch on and Codex's is on.** A place rolled back never goes on where the person had it off.

## Consequences

- A `claude-code` Bot of a new place, with two accounts of one kind, goes on at a limit without being asked to.
- A place updated without the app waits at a limit, as before, until the app has started once or the person sets the switch.
- A place rolled back reads off unless the person had turned both on, and a daemon that then writes the file drops the new fields.

## Rejected

- **Reading an older record's "off" as never set.** It would turn the switch on against a person who turned it off.
- **The daemon alone deciding.** Only the app's mark tells the two kinds of "off" apart.
- **One switch for every engine.** Turning Claude's on by default would turn Codex's on with it.
