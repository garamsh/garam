import assert from "node:assert/strict";
import { test } from "node:test";

import { shape, stale } from "./lucide.mjs";

test("an element is written with its own numbers", () => {
  assert.equal(
    shape("a", ["rect", { width: "20", height: "5", x: "2", y: "3", rx: "1" }]),
    "SvgRect(2, 3, 20, 5, 1, 1)",
  );
  assert.equal(
    shape("a", ["path", { d: "M12 17h.01" }]),
    "SvgPath('M12 17h.01')",
  );
  assert.equal(
    shape("a", [
      "circle",
      { cx: "16.5", cy: "7.5", r: ".5", fill: "currentColor" },
    ]),
    "SvgCircle(16.5, 7.5, .5, filled: true)",
  );
});

test("what the painter does not draw is refused", () => {
  assert.throws(() => shape("a", ["ellipse", {}]), /draws a <ellipse>/);
  assert.throws(
    () => shape("a", ["circle", { cx: "1", cy: "1", r: "1", fill: "red" }]),
    /has fill/,
  );
  assert.throws(() => shape("a", ["line", { x1: "1" }]), /y1=undefined/);
});

test("a committed file that differs from the source is stale", () => {
  assert.deepEqual(
    stale({ a: "new" }, () => "old"),
    ["a"],
  );
  assert.deepEqual(
    stale({ a: "new" }, () => "new"),
    [],
  );
});
