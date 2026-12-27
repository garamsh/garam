import { describe, expect, it } from "vitest";

import { Numbers, type Marks, type Row } from "./numbers";
import { reasonOf, vectors } from "./testing";

type Step = {
  now: number;
  number?: number;
  id?: string;
  until?: number;
  ended?: boolean;
  oldest?: number;
  again?: boolean;
  refused?: string;
  received: number;
  missing: number[];
  kept: number[];
};

const file = vectors<{ name: string; steps: Step[] }[]>("numbers.json");

describe("numbers.json", () => {
  it.each(file)("$name", async ({ steps }) => {
    let marks: Marks | undefined;
    const rows = new Map<number, Row>();
    for (const step of steps) {
      // Read from what was stored alone, as after a restart.
      const numbers = new Numbers(marks, [...rows.values()]);
      const change = numbers.change();
      let said: string | undefined;
      const thrown = await reasonOf(() => {
        if (step.ended) {
          numbers.end(change, step.number!, step.until!);
        } else if (step.number !== undefined) {
          const { number, until, id } = step;
          said = numbers.take(change, number, until!, id);
        }
        numbers.settle(change, step.ended ? 0 : step.oldest!, step.now);
      });
      const reason = thrown || said || "";
      expect(reason).toBe(step.again ? "again" : (step.refused ?? ""));
      numbers.apply(change);
      marks = change.marks;
      for (const row of change.put) rows.set(row.number, row);
      for (const number of change.forget) rows.delete(number);
      const kept = [...rows.values()]
        .filter((row) => !row.ended)
        .map((row) => row.number)
        .sort((a, b) => a - b);
      expect(kept).toEqual(step.kept);
      expect(numbers.marks.through).toBe(step.received);
      expect(numbers.missing(200)).toEqual(step.missing);
    }
  });
});
