# ADR 0402: a screen the desktop and the web both have is drawn once, in lib/design, and each app gives it a port and its words

> Status: accepted
> Date: 2026-12-23

## Context

The desktop app and garam-server's console draw the same screens. Each
had its own drawing, so a change was made twice and the two drifted in
shape and behaviour. `lib/design/src/cowork` already draws the Cowork
once for both, taking the data through a port. The alternative was to
keep two drawings and hold them to the same pictures, which nothing
checks.

## Decision

A screen both apps have is drawn once in `lib/design`; each app gives it
a port that reads and changes its data, and its words. What one app
alone has is not merged.

## Consequences

A change to such a screen is one change here and one pin move in
garam-server, opened together. A screen can use nothing that only one
app has, so whatever differs is an argument of the screen. Every app
holds every word the screen draws.

## Signs the decision was wrong

The port grows members only one app answers, or the screen branches on
which app mounted it, more often than the two apps change together.
