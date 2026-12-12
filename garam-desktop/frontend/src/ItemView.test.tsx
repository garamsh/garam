import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { type HubCore, type Item, ItemState, type Move, Woken } from "./hub";
import { ItemView } from "./ItemView";
import { stubHub } from "./stubHub";
import { stubOrganization } from "./stubOrganization";
import { stubRegisteredBots } from "./stubRegisteredBots";

afterEach(cleanup);

const item = (over: Partial<Item>): Item => ({
  id: "i1",
  product: "p1",
  process: "a",
  parent: "",
  title: "Launch",
  content: "Ship the site",
  state: ItemState.StateOpen,
  subItems: null,
  changedAt: "2026-12-11T10:00:00Z",
  ...over,
});

const move = (over: Partial<Move>): Move => ({
  id: "m1",
  item: "i1",
  from: "a",
  to: ["b"],
  by: "owner",
  at: "2026-12-11T10:00:00Z",
  woken: Woken.WokenTask,
  ...over,
});

const hubOf = (shown: Item, moves: Move[], over: Partial<HubCore> = {}) => ({
  ...stubHub,
  ...stubOrganization,
  ...stubRegisteredBots,
  product: async () => ({
    product: {
      id: "p1",
      name: "Website",
      manager: "owner",
      organization: "acme",
      promotion: { title: "", summary: "", introduction: "", image: "" },
      published: false,
    },
    processes: [
      { id: "a", product: "p1", name: "Draft", owner: "owner", next: ["b"] },
      { id: "b", product: "p1", name: "Review", owner: "ada", next: null },
    ],
  }),
  item: async () => ({ item: shown, moves }),
  items: async () => [shown],
  ...over,
});

const show = (core: HubCore) =>
  render(
    <ItemView
      core={core}
      id="i1"
      names={(id) => ({ owner: "Sam", ada: "Ada" })[id] ?? id}
      open={() => {}}
      back={() => {}}
    />,
  );

test("lists each move with who made it and what became of telling the next owner", async () => {
  show(
    hubOf(item({ process: "b" }), [
      move({ id: "m1", from: "", to: ["a"], woken: Woken.WokenNobody }),
      move({ id: "m2", woken: Woken.WokenHeld }),
      move({ id: "m3", woken: Woken.WokenTask }),
      move({ id: "m4", woken: Woken.WokenNotified }),
    ]),
  );

  const moves = await screen.findByRole("list", { name: "Moves" });
  // The time is the computer's local one, and left out here.
  expect(
    [...moves.children].map((row) =>
      row.textContent!.replace(row.querySelector("time")!.textContent!, ""),
    ),
  ).toEqual([
    "Created in Draftby SamNobody was told",
    "Draft → Reviewby SamHeld: your approval waits in the Inbox",
    "Draft → Reviewby SamThe next owner was told",
    "Draft → Reviewby SamThe next owner was told",
  ]);
});

test("hands an item to its one next process without speaking of sub-items", async () => {
  const handOn = vi.fn(async () => item({ process: "b" }));
  show(hubOf(item({}), [], { handOn }));

  fireEvent.click(await screen.findByRole("button", { name: "Hand on" }));
  const dialog = screen.getByRole("alertdialog");
  expect(
    (screen.getByRole("checkbox", { name: "Review" }) as HTMLInputElement)
      .checked,
  ).toBe(true);
  expect(dialog.textContent).not.toContain("sub-item");
  fireEvent.click(screen.getByRole("button", { name: /^Hand on$/ }));

  await vi.waitFor(() => expect(handOn).toHaveBeenCalledWith("i1", ["b"]));
});

test("offers finishing only at a final process, and nothing once done", async () => {
  show(hubOf(item({ process: "b" }), []));
  expect(await screen.findByRole("button", { name: "Finish" })).toBeDefined();
  expect(screen.queryByRole("button", { name: "Hand on" })).toBeNull();
  cleanup();

  show(hubOf(item({ process: "b", state: ItemState.StateDone }), []));
  await screen.findByText("Done");
  expect(screen.queryByRole("button", { name: "Finish" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Change" })).toBeNull();
});
