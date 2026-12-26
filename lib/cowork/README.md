# lib/cowork

The rules of a Cowork page that every keeper of one applies
(ADR-0363): the kinds a property takes and the check of a value of
each, a page's sheet and its views, the folder mark a sheet carries and
who may have it (`sheet.go`, ADR-0388), the filter, sort, grouping and
cursor of `queryCoworkView`, the roles a share names with the IAM
action each adds, and the roles an organization may make its default
(`access.go`), a task's stages, its moves and whose each is, and the
origin it was made from (`task.go`, ADR-0377), where a task stands while
a bot of its assignee's own does it (`errand.go`, ADR-0398), the limits
of a question sent with a task and of its answer (`question.go`), a
comment's check and where the words it is on stand (`comment.go`,
ADR-0379), what type a file is from its bytes and name (`file.go`), and
the pieces a file is kept in and their sealing (`piece.go`, ADR-0387).
The doc comments in the package are authoritative for each rule.

- **To be imported by** garam-server's `platform/`, by version, for
  the organizations' Cowork, and by `garam-desktop/` for the personal
  one (garam-server ADR 0356, bundles 2a and 4). Neither imports it
  yet.
- **A new kind** is one entry in the `kinds` table in `filter.go`,
  with its constant in `kind.go`, by an ADR.
- **Gate:** `make -C lib/cowork ci`.
