# lib/task

The rules of a task that every keeper of one applies (ADR-0475): its
stages, its moves and whose each is, who may give it on, write it and
delete it, and its helpers with what they may do (`task.go`, ADR-0521), the limits of its title, text, due date, links
and readers (`record.go`), a comment's check and who may delete one
(`comment.go`), the limits of a question and of its answer
(`question.go`), where a task stands while a bot of its assignee's own
does it (`errand.go`, ADR-0398), and the origin it was made from
(`origin.go`). The doc comments in the package are authoritative for
each rule.

- **To be imported by** garam-server's `platform/`, by version, for the
  organizations' tasks, and by `garam-desktop/` for the personal ones.
  Neither imports it yet.
- **It imports neither `lib/cowork` nor a client.** `lib/cowork` keeps
  its own task files until the old operations go (ADR-0475 decision
  22).
- **Gate:** `make -C lib/task ci`.
