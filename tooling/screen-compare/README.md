# Screen compare

How to measure a built screen against its design HTML, before a PR.

1. Read the design's values: `node tooling/screen-compare/cli.mjs values
<design.html> <selector>... --scale tooling/screen-compare/scale.json`.
2. Build the screen, and serve it with the design's words and data.
3. Write a pair list as `example.json` does, and run
   `node tooling/screen-compare/cli.mjs <list.json> <out-dir>`; add
   `--large-text` to see it with text at 200%. It exits 1 on a failure.
4. Put `report.md` and the pictures in the PR; give each difference made
   on purpose one line of why, under the pair's `differs`.
