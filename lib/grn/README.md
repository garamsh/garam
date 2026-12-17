# lib/grn

Garam Resource Names, the one identifier for every resource in garam
(ADR-0132). `docs/architecture/grn-model.md` describes the format, and
the doc comments in `grn.go` are authoritative for constructing,
rendering, parsing and validating one.

- **Imported by** garam-server's `platform/` and `policy/`, by
  version. `catalogue_gen.go` is generated there, by
  `policy/crates/manifest` from `policy/schema`, and lands here first
  (garam-server ADR 0333, decision 5).
- **Gate:** `make -C lib/grn ci`.
