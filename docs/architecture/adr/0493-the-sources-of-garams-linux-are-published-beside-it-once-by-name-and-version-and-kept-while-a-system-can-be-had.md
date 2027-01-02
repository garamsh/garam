# ADR 0493: The sources of garam's Linux are published beside it, once by name and version, and kept while a system can be had

> Status: accepted; supersedes decision 6 of [ADR-0487](./0487-the-signed-list-of-garams-linux-is-one-file-replaced-in-place-numbered-and-expiring-with-its-files-licences-and-sources-at-paths-of-its-own.md) in part; decisions 4 and 6 superseded in part by [ADR-0511](./0511-garams-linux-is-made-from-debian-13-and-states-for-itself-what-the-base-it-left-set-for-it.md)
> Date: 2027-01-01

The PM gave the number and decided the points below.

## Context

garam's Linux hands out Ubuntu's packages in binary form, many of them under
licences that owe their source. ADR-0487 decision 6 named each source and
the dated snapshot to get it from, which leaves what is owed with a service
that is not garam's: the snapshot answers with errors at times, and it no
longer lists every version a system is made of. The sources of one system
measure about 673 MiB.

## Decision

1. **Every source is published, whatever its licence:** that of each package
   of both architectures and of what was built into one. Choosing by licence
   can choose wrong.
2. **Once for each name and version,** at
   `garam/linux-system/sources/<name>/<version>/`, apart from the systems'
   files, `:` of a version's epoch written `_`. A file already there is taken
   where its bytes are the listed ones, and is never overwritten.
3. **The signed list names each source file** with its path, size and
   SHA-256, and `source/sources` points there.
4. **Every file is held to the hashes of its `.dsc`.** apt takes a source
   from the dated snapshot under Ubuntu's signature; a version the snapshot
   does not list is taken from Launchpad, and its `.dsc` names exactly the
   name and version that was built with. One source that cannot be had stops
   the publication.
5. **They are sent only by the publication** of ADR-0487 decision 7, which a
   person starts.
6. **A source is kept while a system that holds its package can be had.**

## Rejected

- **Only the sources that a licence asks for:** the line has to be drawn for
  every package of every week, and the whole is small.
- **Naming the snapshot alone:** what it serves is not garam's to keep.

## Consequences

- A publication depends on the snapshot and on Launchpad answering.
- The storage grows by the sources of each package that changed, and nothing
  removes them.
