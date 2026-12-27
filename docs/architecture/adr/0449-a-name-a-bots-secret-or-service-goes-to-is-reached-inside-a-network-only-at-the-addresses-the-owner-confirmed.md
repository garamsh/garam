# ADR 0449: A name a bot's secret or service goes to is reached inside a network only at the addresses the owner confirmed

> Status: accepted; supersedes in part
> [ADR-0442](./0442-a-clusters-administrator-declares-a-model-provider-and-a-trust-policy-garam-declares-bots-and-workspaces-and-a-cluster-bot-reaches-the-internet-but-never-the-clusters-own-network.md)
> decision 13, where a site the owner named exactly is reached on their
> own network; decision 8 is superseded in part by
> [ADR-0454](./0454-the-egress-gateway-is-given-the-addresses-the-owner-confirmed-for-each-name-and-for-the-host-of-a-model-key.md)
> Date: 2026-12-27

## Context

On a PC, the sites of the owner's HTTP secrets and the hosts of the
services the PC's settings name may be on the owner's own network. The
owner names them by host. This says which addresses such a name stands
for.

## Decision

A name a bot's HTTP secret or service goes to is reached at a public
address, or at an address inside a network that the owner confirmed for
that name, and at no other.

1. **Inside a network** is `10.0.0.0/8`, `172.16.0.0/12`,
   `192.168.0.0/16`, `100.64.0.0/10`, `fc00::/7`, and a public address
   in a network one of the PC's interfaces is in. An IPv4 address that
   IPv6 or NAT64's well-known prefix carries is read as that IPv4
   address. An address of `198.18.0.0/15`, which a VPN or a proxy
   answers in place of a public one, is taken as public.
2. **No one can confirm** the PC's own addresses, a cloud's metadata or
   platform service, or any other address that is not public: loopback,
   link-local, multicast and the reserved ranges. Nothing is sent there.
3. **The app keeps the addresses by name** in `hub.db`, one list for the
   secrets and the services. A name in use no more is forgotten.
4. **The owner is shown the addresses and confirms them** where they add
   a secret, change its sites, and grant a bot its use. They confirm all
   that the name answers then, together. An address they typed as the
   site itself is confirmed by that.
5. **A name that answers an address not confirmed waits.** The Inbox and
   the secrets' screen show the address before and the address now, with
   a button that confirms the new one in place of the old. Until then
   nothing is sent to the new address. A name that answers more than one
   is sent to those that are confirmed or public. A name none of whose
   addresses can be confirmed shows on the secrets' screen alone, with
   the reason.
6. **What is there before this** has its names looked up once, at the
   first start of the version that brings it. The addresses inside a
   network that they answer are taken as confirmed, and the owner is
   told once, with the addresses. A name that does not answer then waits
   as in decision 5 when it first answers one.
7. **The hub's own request with a secret** looks the name up itself and
   connects to an address it checked. It asks no proxy, and connects
   anew for each request.
8. **The egress gateway** is told that a name may be inside a network
   only while its addresses are confirmed and none waits. The app looks
   the names up as long as it runs, and sets the gateway's table again
   when that changes.

A site `*.` is reached inside a network by the hub's request alone, and
each name under it is confirmed by itself. At most eight names under one
such site wait for the owner at a time; a request to another is refused,
and the owner is not asked of it. The gateway reaches such a
site at a public address, as before.

A cluster is no part of this. Its administrator may be given the same
choice, and it is not made for them.

## Consequences

- A device on the owner's network that is given another address waits
  for the owner's confirmation. A fixed address there avoids it.
- A service on the PC itself is not reached by the name of the PC.
- The hub's request with a secret no longer goes through a proxy that
  the app's environment names.

## Signs the decision was wrong

- Owners confirm changed addresses so often that they stop reading them.
- A name in use answers its addresses in turn, a few at a time, and
  waits again after each confirmation.
- Owners need the hub's request with a secret to go through a proxy.
