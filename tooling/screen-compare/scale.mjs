// The size steps a screen keeps to. A design value off the steps is
// right as the nearest step, so these answer what a screen may show.
import { readFileSync } from "node:fs";

const number = (v) => typeof v === "number" && Number.isFinite(v);

/** Reads and checks the scale file at path. */
export function readScale(path) {
  const given = JSON.parse(readFileSync(path, "utf8"));
  const { steps, snap = {} } = given.fontSize ?? {};
  const { unit, also = [] } = given.spacing ?? {};
  if (!Array.isArray(steps) || !steps.length || !steps.every(number))
    throw new Error(`${path}: fontSize.steps is not a list of numbers`);
  if (!Object.values(snap).every(number))
    throw new Error(`${path}: fontSize.snap holds a non-number`);
  if (!number(unit) || unit <= 0 || !Array.isArray(also) || !also.every(number))
    throw new Error(`${path}: spacing takes a unit and a list of also`);

  return {
    /** The font sizes right for a design's: two where it sits between. */
    fontSizes(value) {
      if (steps.includes(value)) return [value];
      if (snap[value] !== undefined) return [snap[value]];
      const least = Math.min(...steps.map((s) => Math.abs(s - value)));
      return steps.filter((s) => Math.abs(s - value) === least);
    },
    /** The paddings and gaps right for a design's. */
    spacings(value) {
      // An overlap is no space the steps speak of.
      if (value < 0 || also.includes(value)) return [value];
      const below = Math.floor(value / unit) * unit;
      const near = [below, below + unit, ...also];
      const least = Math.min(...near.map((s) => Math.abs(s - value)));
      return near.filter((s) => Math.abs(s - value) === least);
    },
  };
}
