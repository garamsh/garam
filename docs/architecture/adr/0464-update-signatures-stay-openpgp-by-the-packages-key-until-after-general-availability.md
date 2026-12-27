# ADR 0464: Update signatures stay OpenPGP by the packages key until after general availability

> Status: accepted
> Date: 2026-12-28

## Context

An installed garam checks what it downloads against a detached OpenPGP
signature by the packages key (ADR-0322, ADR-0395). The Update Framework
(TUF, `go-tuf`) is the other established design: beside authenticity it
limits how long an old list can be served as current, by signed metadata
that expires.

Metadata that expires has to be signed again on a schedule, releases or
not. Where that signing stops, every installed copy stops taking updates.

## Decision

1. **garam does not move to TUF before general availability.** The
   signed files, their names and addresses, and the key stay as they are.
2. **What the signature holds** is what
   [desktop-update.md](../desktop-update.md) §What is downloaded and what
   is checked states: that a version is garam's and unchanged, and that a
   version older than one that ran is not taken.
3. **What it does not hold** is that the newest release is the one
   offered. A person compares the version and date shown with the release
   announced elsewhere.
4. **The move stays open.** A release publishes TUF metadata beside the
   files of today, an app that reads it is shipped, and the files of
   today go on being published until no installed app that reads only
   them is supported.
5. **The decision is read again** in the security review of the whole
   product before general availability, and when a sign below appears.

## Consequences

- Releases need no scheduled signing, and a month without one stops
  nobody's updates.
- The limit of decision 3 stands until the move.

## Signs the decision was wrong

A server or mirror is found to have served an old list as current. The
files come to be served by parties other than garam's release storage. A
closed hole has to reach installed copies within a bounded time, or a
customer or a review requires that. One signing key is no longer enough,
for example where roles or several signers are needed.
