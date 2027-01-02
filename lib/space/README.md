# lib/space

The rules by which a person's devices keep their own documents, tasks
and skills in step through garam (ADR-0522): what an item holds
(`content.go`), the limits (`space.go`), what a device does with an item
(`step.go`), how two changes of one become one (`merge.go`, and for
Markdown `body.go`, a canvas `canvas.go`, a task `tasks.go`), where a
page stands (`tree.go`) and which PC starts a bot (`who.go`). The doc
comments in the package are authoritative for each rule.

- **To be imported by** `garam-desktop/`, and by garam-server's
  `platform/`, by version, for the limits, the kinds and `Whole`.
  Neither imports it yet.
- **The phone keeps the same rules in Dart**, held to the files of
  [`vectors/`](./vectors/README.md). A change to a rule changes its
  vectors in the same pull request.
- **It imports `lib/task`**, by whose rules a move is made again over
  what garam has, and no client.
- **Gate:** `make -C lib/space ci`.
