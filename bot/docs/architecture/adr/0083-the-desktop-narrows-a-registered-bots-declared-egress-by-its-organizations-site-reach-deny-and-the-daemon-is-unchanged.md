# ADR 0083: The desktop narrows a registered bot's declared egress by its organization's site-reach deny, and the daemon is unchanged

> Status: accepted; completes ADR 0080 for the hosts a workspace reaches
> Date: 2026-12-13

Decided for garamsh/garam#2762, which ADR 0080 named as its follow-up.
Only the bot registered with an organization is bound (ADR 0082).

## Context

- ADR 0080 enforced an organization's decision on tool calls, secrets
  and the hosts a secret is sent to at the hub, and left a bot's
  declared `permissions.egress` hosts alone: the daemon enforces them
  when it acquires the workspace and holds no organization decision.
  The Permissions tab showed an organization's deny of a declared host
  while the workspace still reached it.
- #2762 offered two ways: the desktop passes the denied hosts with the
  declaration, or the daemon asks. Either changes the daemon's
  interface 12 and needs a release.
- The declaration is already the daemon's input, held by the daemon and
  enforced from what it holds, and a Bot that declares no egress has a
  workspace with no network.

## Decision

1. **The desktop declares the narrowed hosts; the daemon is not
   changed.** For each active registered bot the desktop reads the hosts
   its owner declared, asks the organization's site-reach decision for
   each through `orgpolicy.View` (ADR 0080, 0082), and has the place
   replace the Bot declaring the hosts the organization allows. The
   daemon enforces what it is declared, as it does for any Bot, so no
   interface and no release changes.
2. **The offline rule is ADR 0080's.** `orgpolicy.View` answers a host
   with the last decision kept, within the maximum age, and answers as
   denied one with none fetched, so the declared hosts the organization
   could cover are left out until a decision is held. A 404 from the
   organization leaves out every host.
3. **The owner's hosts are kept beside the narrowed ones.** The Bot's
   annotation `garam.sh/declared-egress` holds the hosts the owner
   declared whenever the spec holds fewer. The settings form reads the
   annotation, so the owner sees and edits what they declared, and a
   host the organization allows again is declared again. Saving the form
   of a bot that was narrowed keeps it narrowed: the owner's hosts are
   written to the annotation, and the spec keeps only those it already
   declared, so a host the owner adds waits for the next pass and none
   the organization denied is declared in between.
4. **The carrier's round does it, before the mail.** Every 30 seconds
   each active registered bot is read and narrowed, and only then is its
   mail delivered, so no task starts on a wider network than the pass
   allows. A Bot that already
   declares what it would be given is not replaced, so nothing restarts
   without a change. A change replaces the Bot after its current task,
   as every edit of a declaration does.
5. **A bot is contained before it has a credential.** On acceptance the
   desktop has the place declare none of the hosts the owner declared,
   keeping them in the annotation, before it issues the bot's
   credential. Where that fails, no credential is issued and the next
   sync tries again, so the first task never runs on the owner's list.
6. **A decision that cannot be read declares nothing.** Any error
   reading the decision (the policy service, the place, the daemon being
   busy), and not only an organization that cannot be reached, leaves the
   bot declaring no host until the decision is read. A registration that
   ended is not narrowed: the bot is removed from this PC (ADR 0082).
7. **A personal bot is not touched.** Only a bot whose registration is
   active is narrowed; the others keep what their owner declared.

## Consequences

- A host an organization forbids stops being reachable from a registered
  bot's workspace within one round plus the task the bot is in, and one
  it allows again comes back the same way.
- A change of decision restarts the bot after its task, as any edit of
  its declaration does. Decisions change rarely.
- A host the owner adds is reachable from the next round, at most 30
  seconds after the save, and never wider than the organization allows.

## Signs the decision was wrong

- Organizations change decisions so often that restarting after the
  task is felt, which would need the daemon to hold the deny and apply
  it without replacing the Bot.
- A second writer of a Bot's declaration races the annotation.

## Rejected

- **The daemon asking the platform.** It would give the daemon an
  account and an organization it does not hold, and interface 12 a new
  dependency.
- **A deny list the desktop passes beside the declaration.** The daemon
  would need a field and a release, and a daemon restart that lost the
  list would widen the network.
