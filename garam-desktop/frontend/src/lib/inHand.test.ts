import { expect, test } from "vitest";

import type * as worktask from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/worktask";
import { inHand } from "./inHand";

const task = (assignee: string, title: string, stage = "doing") =>
  ({ title, stage, assignee: { id: assignee } }) as worktask.Task;
const more = (title: string, others: number) => `${title} +${others}`;

test("names one task under way and counts the others", () => {
  const tasks = [
    task("a", "First"),
    task("a", "Second"),
    task("b", "Done", "done"),
    task("c", "Only"),
  ];

  expect(inHand(tasks, () => true, more)).toEqual(
    new Map([
      ["a", "First +1"],
      ["c", "Only"],
    ]),
  );
});
