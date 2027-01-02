// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type { PageTaskEnv } from "@garam/design/cowork/env/env";

import type { CoworkCore } from "../core/coworkCore";
import type { WorkTaskCalls } from "../core/workTasks";
import { PageTasksFrame } from "./PageTasksFrame";

afterEach(cleanup);

// A task opened beside the page leaves the page as it was.
test("a task opens beside the page", () => {
  const core = {
    tasks: {},
    coworkSpace: () => ({ taskPeople: async () => [] }),
  } as unknown as CoworkCore;
  const calls = {
    get: () => new Promise(() => {}),
  } as unknown as WorkTaskCalls;
  const open = vi.fn();
  render(
    <PageTasksFrame
      core={core}
      space="acme"
      spaceName="Acme"
      pages={{ getPage: async () => ({ title: "" }) } as never}
      titleOf={() => undefined}
      openPage={() => {}}
      open={open}
      newFrame
      calls={calls}
    >
      {(tasks) => (
        <>
          <input aria-label="page" />
          <button type="button" onClick={() => tasks?.open("t1")}>
            line
          </button>
        </>
      )}
    </PageTasksFrame>,
  );
  const box = screen.getByLabelText("page");
  fireEvent.click(screen.getByRole("button", { name: "line" }));
  expect(screen.getByRole("complementary")).toBeTruthy();
  expect(open).not.toHaveBeenCalled();
  expect(screen.getByLabelText("page")).toBe(box);
});

// A line of words is given as a task made in the page, and only in the
// new frame.
test("the new frame gives a line of a page as a task", async () => {
  const create = vi.fn(async (_org: string, _draft: unknown) => ({
    org: "acme",
    id: "t1",
    title: "Send it",
    links: [],
    moves: [],
    assignee: { id: "b", name: "Jin", bot: true },
    requestedBy: { id: "b", name: "Jin", bot: true },
    last: { id: "m1", at: "2027-01-01T09:00:00Z" },
    version: 1,
  }));
  const pageLines = vi.fn(async () => [
    {
      id: "t2",
      title: "Theirs",
      status: "planned",
      assignee: { id: "b", name: "Jin", bot: true },
      helpers: [{ id: "c", name: "Mina", bot: true }],
    },
  ]);
  const core = {
    tasks: {},
    coworkSpace: () => ({ taskPeople: async () => [] }),
  } as unknown as CoworkCore;
  let given: PageTaskEnv | undefined;
  const frame = (newFrame: boolean) => (
    <PageTasksFrame
      core={core}
      space="acme"
      spaceName="Acme"
      pages={{ getPage: async () => ({ title: "" }) } as never}
      titleOf={() => undefined}
      openPage={() => {}}
      open={() => {}}
      newFrame={newFrame}
      calls={{ create, pageLines } as unknown as WorkTaskCalls}
    >
      {(tasks) => {
        given = tasks;
        return null;
      }}
    </PageTasksFrame>
  );
  const shown = render(frame(false));
  expect(given?.port.lines).toBeUndefined();
  expect(given?.port.assign).toBeUndefined();
  shown.rerender(frame(true));

  expect(await given!.port.lines!("p1")).toEqual([
    expect.objectContaining({
      id: "t2",
      stage: "delivered",
      helpers: [expect.objectContaining({ id: "c" })],
    }),
  ]);
  await given!.port.assign!({
    page: { id: "p1", title: "Plans" },
    title: "Send it",
    holders: ["b", "c"],
  });

  expect(create).toHaveBeenCalledWith(
    "acme",
    expect.objectContaining({
      title: "Send it",
      assignee: "b",
      helpers: ["c"],
      madeIn: "p1",
      links: ["grn:acme/iam/document/p1"],
    }),
  );
});
