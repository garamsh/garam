import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { stubLocalStorage } from "@garam/design/testing/storage";

import type { CoworkCore, StoredPage } from "../core/coworkCore";
import type { WorkTaskCalls } from "../core/workTasks";
import { CoworkRecent } from "./CoworkRecent";

stubLocalStorage();

afterEach(cleanup);

const page = (id: string, title: string, over: Partial<StoredPage> = {}) =>
  ({
    id,
    parent: "",
    title,
    kind: "page",
    editor: "",
    changedAt: "2027-01-01T00:00:00Z",
    trashedAt: "",
    ...over,
  }) as StoredPage;

const task = (id: string, over: object) => ({
  id,
  org: "o1",
  title: id,
  stage: "working",
  assignee: { id: "u1", name: "Nuri", bot: false },
  links: null,
  origin: "",
  last: { at: "2027-01-01T00:00:00Z" },
  doneAt: "",
  ...over,
});

test("counts a page's tasks on its row and lists the rest by themselves", async () => {
  const link = "grn:o1/iam/document/p1";
  const open = [
    task("Draft", { links: [link] }),
    task("Call them", { origin: "chat/m1" }),
  ];
  const done = [
    task("Gather", { links: [link], doneAt: "2027-01-01T00:00:00Z" }),
  ];
  const pages: Record<string, StoredPage[]> = {
    o1: [
      page("p1", "Launch plan"),
      page("f1", "A folder", { sheet: { folder: true } as never }),
      page("p2", "Thrown away", { trashedAt: "2027-01-01T00:00:00Z" }),
    ],
    "": [page("p3", "Notes")],
  };
  const core = {
    coworkSpace: (id: string) => ({
      pages: { list: async () => ({ pages: pages[id] ?? [] }) },
      taskPeople: async () => [],
    }),
  } as unknown as CoworkCore;
  const calls = {
    list: async (finished: boolean) => ({ tasks: finished ? done : open }),
  } as unknown as WorkTaskCalls;
  const openPage = vi.fn();
  const openTask = vi.fn();

  render(
    <CoworkRecent
      core={core}
      spaces={[
        { id: "o1", name: "Acme" },
        { id: "", name: "My documents" },
      ]}
      openPage={openPage}
      openTask={openTask}
      newDocument={() => {}}
      calls={calls}
    />,
  );

  await waitFor(() => expect(screen.getByText("Launch plan")).toBeDefined());
  expect(screen.getByText("1 of 2 tasks done")).toBeDefined();
  expect(screen.getByText("Notes")).toBeDefined();
  expect(screen.queryByText("A folder")).toBeNull();
  expect(screen.queryByText("Thrown away")).toBeNull();
  expect(screen.queryByText("Draft")).toBeNull();

  fireEvent.click(screen.getByText("Launch plan"));
  expect(openPage).toHaveBeenCalledWith("o1", "p1");
  fireEvent.click(screen.getByText("Call them"));
  expect(openTask).toHaveBeenCalledWith("o1", "Call them");
});

test("asks a person who has made nothing for a first page or task", async () => {
  const core = {
    coworkSpace: () => ({
      pages: { list: async () => ({ pages: [] }) },
      taskPeople: async () => [],
    }),
  } as unknown as CoworkCore;
  const calls = {
    list: async () => ({ tasks: [] }),
  } as unknown as WorkTaskCalls;
  const newDocument = vi.fn();
  const giveTask = vi.fn();

  render(
    <CoworkRecent
      core={core}
      spaces={[{ id: "", name: "My documents" }]}
      openPage={() => {}}
      openTask={() => {}}
      newDocument={newDocument}
      giveTask={giveTask}
      calls={calls}
    />,
  );

  fireEvent.click(await screen.findByRole("button", { name: "New document" }));
  expect(newDocument).toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Give a task" }));
  expect(giveTask).toHaveBeenCalled();
});

test("lists every page and file without the tasks, narrowed to files", async () => {
  const pages = [
    page("p1", "Zebra"),
    page("p2", "Apple", { file: {} as never }),
  ];
  const core = {
    coworkSpace: () => ({
      pages: { list: async () => ({ pages }) },
      taskPeople: async () => [],
    }),
  } as unknown as CoworkCore;
  const calls = {
    list: async () => ({ tasks: [task("Alone", { org: "" })] }),
  } as unknown as WorkTaskCalls;

  render(
    <CoworkRecent
      core={core}
      spaces={[{ id: "", name: "My documents" }]}
      openPage={() => {}}
      openTask={() => {}}
      newDocument={() => {}}
      all
      calls={calls}
    />,
  );

  // jsdom lays nothing out, and the list of a select scrolls to its choice.
  Element.prototype.scrollIntoView = () => {};
  await waitFor(() => expect(screen.getByText("Zebra")).toBeDefined());
  expect(screen.queryByText("Alone")).toBeNull();
  fireEvent.keyDown(screen.getByRole("combobox", { name: "Kind" }), {
    key: "ArrowDown",
  });
  fireEvent.keyDown(await screen.findByRole("option", { name: "Files" }), {
    key: "Enter",
  });
  await waitFor(() => expect(screen.queryByText("Zebra")).toBeNull());
  expect(screen.getByText("Apple")).toBeDefined();
});
