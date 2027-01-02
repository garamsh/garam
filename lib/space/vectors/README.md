# The vectors of a person's space

Each file holds cases of one rule of `lib/space` (ADR-0522). A device
written in another language is held to the same files, so that two
devices never decide one case in two ways. `merge.json` and `steps.json`
bind every device that writes; the other files bind a device that does
what they are about.

- `merge.json`: `Merge`. `base` is absent where the two have no content
  in common. Contents are compared as JSON, not by their bytes.
- `steps.json`: `Next`.
- `agreed.json`: `Agreed`.
- `tree.json`: `Arrange`, `Under`, `Between` and `Spread`.
- `calls.json`: `Calls`.
- `whole.json`: `Whole`.

What is wanted is written by hand and never taken from a run.
