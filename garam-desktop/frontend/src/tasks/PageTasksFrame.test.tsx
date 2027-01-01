// @vitest-environment jsdom
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type { CoworkCore } from "../core/coworkCore";
import type { WorkTaskCalls } from "../core/workTasks";
import { PageTasksFrame } from "./PageTasksFrame";

afterEach(cleanup);

const sam = { id: "owner", name: "Sam", bot: false, you: true };

function show(space: string, read: object = {}) {
  const create = vi.fn(async (..._: unknown[]) => ({
    org: space,
    id: "t1",
    title: "Send it",
    links: [],
    moves: [],
    assignee: sam,
    requestedBy: sam,
    last: { id: "m1", at: "2027-01-01T09:00:00Z" },
    version: 1,
  }));
  const calls = {
    create,
    ownName: vi.fn(async () => ""),
    ofPage: vi.fn(async () => []),
  } as unknown as WorkTaskCalls;
  const core = {
    tasks: {},
    coworkSpace: () => ({
      people: async () => [sam],
      taskPeople: async () => [sam],
      tree: async () => [],
    }),
  } as unknown as CoworkCore;
  const made = vi.fn();
  const open = vi.fn();
  render(
    <PageTasksFrame
      core={core}
      space={space}
      spaceName="Acme"
      pages={{ getPage: async () => read as never }}
      titleOf={() => "Launch plan"}
      openPage={() => {}}
      open={open}
      calls={calls}
    >
      {(given) =>
        given ? (
          <>
            <button
              onClick={() =>
                given.make(
                  {
                    title: "Send it",
                    text: "Send it today",
                    origin: "comment/p1/c1",
                  },
                  made,
                )
              }
            >
              ask
            </button>
            <button onClick={() => given.open("t9")}>open</button>
            <p>{Object.values(given.words).join(" | ")}</p>
          </>
        ) : (
          <p>no tasks</p>
        )
      }
    </PageTasksFrame>,
  );
  return { create, made, open };
}

const createTask = async () => {
  fireEvent.click(screen.getByRole("button", { name: "ask" }));
  expect(await screen.findByText("Launch plan")).toBeTruthy();
  const button = screen.getByRole("button", { name: "Create" });
  await waitFor(() => expect(button.hasAttribute("disabled")).toBe(false));
  fireEvent.click(button);
};

test.each([
  ["acme", "grn:acme/iam/document/p1"],
  ["", "page/p1"],
])(
  "makes a task in the space %j with its page linked and its origin",
  async (space, link) => {
    const { create, made } = show(space);
    await createTask();
    await waitFor(() => expect(made).toHaveBeenCalled());
    expect(create).toHaveBeenCalledWith(
      space,
      expect.objectContaining({
        title: "Send it",
        text: "Send it today",
        links: [link],
        origin: "comment/p1/c1",
        assignee: "owner",
      }),
    );
    const draft = create.mock.calls[0]![1] as { id: string };
    expect(made).toHaveBeenCalledWith(draft.id);
  },
);

// The tree keeps the title a page was listed with.
test("names the linked page by the title it has now", async () => {
  show("acme", { title: "Launch plan, renamed" });
  fireEvent.click(screen.getByRole("button", { name: "ask" }));
  expect(await screen.findByText("Launch plan, renamed")).toBeTruthy();
});

test("opens a task's screen in the space of its page", () => {
  const { open } = show("acme");
  fireEvent.click(screen.getByRole("button", { name: "open" }));
  expect(open).toHaveBeenCalledWith("acme", "t9");
});

test("says the words a document asks for a task in", () => {
  show("acme");
  expect(
    screen.getByText("Create task | New task | A task you may not open"),
  ).toBeTruthy();
});

test("gives a screen no tasks where the core keeps none", () => {
  render(
    <PageTasksFrame
      core={{ coworkSpace: () => ({}) } as unknown as CoworkCore}
      space=""
      spaceName="You"
      pages={{ getPage: async () => ({}) as never }}
      titleOf={() => undefined}
      openPage={() => {}}
      open={() => {}}
    >
      {(given) => <p>{given ? "tasks" : "no tasks"}</p>}
    </PageTasksFrame>,
  );
  expect(screen.getByText("no tasks")).toBeTruthy();
});
