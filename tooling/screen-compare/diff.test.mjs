// The gap between a pair and the one before it.
import assert from "node:assert/strict";
import { it } from "node:test";

import { diff } from "./diff.mjs";
import { readScale } from "./scale.mjs";

const box = (y) => ({
  x: 0,
  y,
  width: 100,
  height: 40,
  fontSize: 14,
  fontWeight: 400,
  lineHeight: 20,
  color: "#000000",
  backgroundColor: "#ffffff",
  borderColor: null,
  borderWidth: [0, 0, 0, 0],
  borderRadius: [0, 0, 0, 0],
  padding: [0, 0, 0, 0],
  text: "",
});

it("fails a gap 3px wider and passes one 2px wider", () => {
  const before = { design: box(0), screen: box(0) };
  const gaps = (y) =>
    diff(box(50), box(y), before)
      .filter((row) => row.property === "gap (vertical)")
      .map((row) => row.difference);

  assert.deepEqual(gaps(52), []);
  assert.deepEqual(gaps(53), ["+3"]);
});

it("takes either neighbour of a size between two steps", () => {
  const scale = readScale(new URL("./scale.json", import.meta.url));
  const off = (design, screen) =>
    diff(
      { ...box(0), ...design },
      { ...box(0), ...screen },
      null,
      {},
      scale,
    ).map((row) => row.property);

  assert.deepEqual(off({ fontSize: 12.5 }, { fontSize: 12 }), []);
  assert.deepEqual(off({ fontSize: 12.5 }, { fontSize: 13 }), []);
  assert.deepEqual(off({ fontSize: 12.5 }, { fontSize: 12.5 }), ["fontSize"]);
  assert.deepEqual(off({ fontSize: 13.5 }, { fontSize: 13 }), ["fontSize"]);
  // 10px stands for 8 or 12, so 14 is 2px off and 15 is 3px off.
  const sides = (v) => ({ padding: [v, v, v, v] });
  assert.deepEqual(off(sides(10), sides(14)), []);
  assert.deepEqual(off(sides(10), sides(15)), ["padding"]);
});
