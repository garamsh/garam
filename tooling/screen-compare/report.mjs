// Writes the results as Markdown a pull request can carry.

const cell = (value) => String(value).replaceAll("|", "\\|");

function table(heads, rows) {
  const line = (cells) => `| ${cells.map(cell).join(" | ")} |`;
  return [line(heads), line(heads.map(() => "---")), ...rows.map(line)].join(
    "\n",
  );
}

// One row for a difference every view shows alike, naming the views.
function merge(results) {
  const rows = new Map();
  for (const { view, found } of results)
    for (const row of found) {
      const key = JSON.stringify(row);
      if (!rows.has(key)) rows.set(key, { ...row, views: [] });
      rows.get(key).views.push(view);
    }
  return [...rows.values()];
}

/**
 * The report of a run: results hold, per view, its name and the rows
 * found, each row naming its pair.
 */
export function report(results, pairs) {
  const rows = merge(results);
  const of = (kind) => rows.filter((row) => row.kind === kind);
  const where = (row) =>
    row.views.length === results.length ? "all" : row.views.join(", ");
  const values = (row) => [
    row.pair,
    row.property,
    row.design,
    row.screen,
    row.difference,
  ];
  const heads = ["Pair", "Property", "Design", "Screen", "Difference"];

  const fails = of("fail");
  const out = [
    `Screen compare: ${pairs} pairs in ${results.length} views ` +
      `(${results.map((r) => r.view).join(", ")}), ` +
      `${fails.length} differences outside the limits.`,
  ];
  if (fails.length)
    out.push(
      table(
        [...heads, "Views"],
        fails.map((row) => [...values(row), where(row)]),
      ),
    );
  if (of("intended").length)
    out.push(
      "Different on purpose:",
      table(
        [...heads, "Why", "Views"],
        of("intended").map((row) => [...values(row), row.why, where(row)]),
      ),
    );
  if (of("text").length)
    out.push(
      "Text differs, so the width is not judged:",
      table(
        [...heads, "Views"],
        of("text").map((row) => [...values(row), where(row)]),
      ),
    );
  if (of("large").length)
    out.push(
      "With text at 200%:",
      table(
        ["Pair", "Trouble", "Views"],
        of("large").map((row) => [row.pair, row.trouble, where(row)]),
      ),
    );
  return out.join("\n\n") + "\n";
}
