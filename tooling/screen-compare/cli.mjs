#!/usr/bin/env node
// screen-compare <list.json> <out-dir> [--large-text]
// screen-compare values <design.html> <selector>...
//   [--width 1440] [--height 900] [--theme light] [--scale scale.json]
// Exits 0 where every pair passes, 1 where one does not, and 2 where
// nothing could be judged.
import { parseArgs } from "node:util";

import { compare } from "./compare.mjs";
import { readList } from "./list.mjs";
import { readScale } from "./scale.mjs";
import { values } from "./values.mjs";

const USAGE =
  "usage: screen-compare <list.json> <out-dir> [--large-text]\n" +
  "       screen-compare values <design.html> <selector>... " +
  "[--width 1440] [--height 900] [--theme light] [--scale scale.json]";

try {
  const { positionals, values: flags } = parseArgs({
    allowPositionals: true,
    options: {
      width: { type: "string", default: "1440" },
      height: { type: "string", default: "900" },
      theme: { type: "string", default: "light" },
      scale: { type: "string" },
      "large-text": { type: "boolean", default: false },
    },
  });
  if (positionals[0] === "values" && positionals.length > 2) {
    const [, file, ...selectors] = positionals;
    process.stdout.write(
      await values(
        file,
        selectors,
        {
          width: Number(flags.width),
          height: Number(flags.height),
          theme: flags.theme,
        },
        flags.scale && readScale(flags.scale),
      ),
    );
  } else if (positionals.length === 2) {
    const [list, out] = positionals;
    const { text, passed } = await compare(readList(list), out, {
      largeText: flags["large-text"],
    });
    process.stdout.write(text);
    process.exitCode = passed ? 0 : 1;
  } else {
    console.error(USAGE);
    process.exitCode = 2;
  }
} catch (error) {
  console.error(`screen-compare: ${error.message}`);
  process.exitCode = 2;
}
