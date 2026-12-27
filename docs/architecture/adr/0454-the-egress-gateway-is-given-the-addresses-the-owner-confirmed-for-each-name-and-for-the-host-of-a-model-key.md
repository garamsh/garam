# ADR 0454: The egress gateway is given the addresses the owner confirmed for each name, and for the host of a model key

> Status: accepted; supersedes in part
> [ADR-0449](./0449-a-name-a-bots-secret-or-service-goes-to-is-reached-inside-a-network-only-at-the-addresses-the-owner-confirmed.md)
> decision 8, where a name is told to the gateway only while none of its
> addresses waits; adds the hosts of model keys to its scope
> Date: 2026-12-27

## Context

ADR-0449 has the owner confirm the addresses inside a network that a
name of an HTTP secret or a service goes to. `sluice` v0.1.0-dev.11
takes a list of addresses for a destination of a workspace's `internal`
and for the model API of an `llm` secret, and records an address it
refused.

## Decision

1. **The table names the addresses.** Each site the owner named exactly,
   and each host of a service of the PC's settings, is in `internal`
   with its list in `internalAddresses`: the addresses the owner
   confirmed for the name. The gateway reaches it at one of these or at
   a public address, and at no other.
2. **The host of a model key follows the same rule.** It is reached at a
   public address, or at one inside a network that the owner confirmed.
   Its list is the secret's `addresses`. The owner confirms it as a
   site's, on the same screens and in the Inbox.
3. **There is always a list.** A name with no confirmed address has an
   empty one, and so has one whose addresses cannot be read. The table
   is given again once they can.
4. **A name that waits goes on with what is confirmed.** An address that
   waits is in no list until the owner confirms it.
5. **What the gateway refused asks the owner.** The app reads the
   refusals from the gateway's records every 10 seconds and looks those
   names up again. An address that is not confirmed then waits as in
   ADR-0449 decision 5.
6. **The app looks every name up once at its start,** and each minute
   only a name that waits and one that has not answered since the start.
   One that answers what is confirmed again waits no more, and one in
   use no more is forgotten.
7. **The model keys there are before this** have their names looked up
   once, at the first start of the version that brings it, by the rule
   of ADR-0449 decision 6. The sites taken before are not taken again.
8. **An address taken back is left to no gateway.** A generation of the
   gateway that runs still and holds an address the owner confirms no
   more ends at once.

The other decisions of ADR-0449 stand.

## Consequences

- A model at a public address, as nearly every one is, is reached as
  before, and its owner is asked nothing.
- A changed address is refused from the first request on, and the owner
  is asked within about ten seconds of it.
- An update or a return to the version before ends no connection of a
  bot's. Each version gives its table to its own gateway alone.
- A person who goes back to a version before this and forward again may
  be asked to confirm a model's address inside a network once more.

## Signs the decision was wrong

- A model host answers its addresses in turn, a few at a time, and waits
  again after each confirmation.
- The gateway's refusals name addresses the app's own look-up does not
  find.
