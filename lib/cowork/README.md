# lib/cowork

The rules of a Cowork page that every keeper of one applies
(ADR-0363): the kinds a property takes and the check of a value of
each, a page's sheet and its views, and the filter, sort, grouping and
cursor of `queryCoworkView`. The doc comments in the package are
authoritative for each rule.

- **To be imported by** garam-server's `platform/`, by version, for
  the organizations' Cowork, and by `garam-desktop/` for the personal
  one (garam-server ADR 0356, bundles 2a and 4). Neither imports it
  yet.
- **A new kind** is one entry in the `kinds` table in `filter.go`,
  with its constant in `kind.go`, by an ADR.
- **Gate:** `make -C lib/cowork ci`.
