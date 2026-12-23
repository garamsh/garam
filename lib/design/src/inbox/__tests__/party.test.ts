import { describe, expect, test } from "vitest";

import type { Party, Task } from "../../cowork/port/model";
import { partyOf } from "../party";

const me: Party = { id: "u/me", name: "Me", bot: false };
const ann: Party = { id: "u/ann", name: "Ann", bot: false };
const bo: Party = { id: "u/bo", name: "Bo", bot: false };

const task = (over: Partial<Task>) =>
  ({
    stage: "doing",
    status: "doing",
    assignee: me,
    requestedBy: ann,
    last: { move: "take", by: me },
    ...over,
  }) as Task;

describe("whose name a task stands under", () => {
  test.each([
    ["given to them", {}, ann],
    ["given by them", { assignee: bo, requestedBy: me }, bo],
    [
      "asked of them",
      { stage: "yours", last: { move: "ask", by: bo } } as Partial<Task>,
      bo,
    ],
    [
      "their own that waits for another",
      { stage: "waiting", requestedBy: me, next: bo } as Partial<Task>,
      bo,
    ],
    ["theirs alone", { requestedBy: me }, me],
  ])("of one %s", (_, over, party) => {
    expect(partyOf(task(over), me.id)).toEqual(party);
  });

  // Where who the person is was not read, a name that could be theirs is
  // left out.
  test("names nobody who could be the person before they are known", () => {
    expect(partyOf(task({}), undefined)).toBeUndefined();
    expect(partyOf(task({ stage: "yours" }), undefined)).toEqual(ann);
    expect(
      partyOf(task({ stage: "delivered", assignee: bo }), undefined),
    ).toEqual(bo);
  });
});
