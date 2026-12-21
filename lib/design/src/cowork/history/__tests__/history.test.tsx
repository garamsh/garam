import {
  act,
  renderHook,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { mount } from "../../../testing/cowork";
import type { Version } from "../../port/model";
import type { CoworkPort } from "../../port/port";
import { History, type HistoryActions } from "../history";
import { historyRows } from "../rows";
import { useVersions } from "../use-versions";

const at = (minutes: number) => Date.now() - minutes * 60_000;
const version = (over: Partial<Version> & { at: number }): Version => ({
  by: "minji",
  authors: ["minji"],
  title: "Kickoff",
  blocks: [],
  values: {},
  ...over,
});

const v1 = version({
  at: at(30),
  blocks: [
    { id: "x", type: "p", text: "one", by: "me" },
    { id: "y", type: "p", text: "to go", by: "me" },
  ],
});
const v2 = version({
  at: at(10),
  authors: ["minji", "loa"],
  by: "loa",
  blocks: [
    { id: "x", type: "p", text: "one changed", by: "me" },
    { id: "z", type: "p", text: "added", by: "loa" },
  ],
});

const actions = (): HistoryActions => ({
  name: vi.fn(),
  restore: vi.fn(),
  takeBack: vi.fn(),
  notify: vi.fn(),
});

function open(
  versions: Version[],
  over: { hasChildren?: boolean; a?: HistoryActions } = {},
) {
  const a = over.a ?? actions();
  const preview = vi.fn();
  const close = vi.fn();
  const utils = mount(
    <History
      open
      close={close}
      closed={() => {}}
      preview={preview}
      versions={versions}
      hasChildren={over.hasChildren ?? false}
      actions={a}
    />,
  );
  return { ...utils, a, preview, close };
}

describe("the history's lines", () => {
  it("makes a bot's task one line from its start to its end, newest first", () => {
    const start = version({ at: 1, by: "loa", cause: "sum up", task: "start" });
    const mid = version({ at: 2, by: "loa" });
    const other = version({ at: 3, by: "minji" });
    const end = version({ at: 4, by: "loa", task: "end" });
    const before = version({ at: 0 });
    const rows = historyRows([end, other, mid, start, before]);
    expect(rows.map((r) => r.kind)).toEqual(["task", "one"]);
    const task = rows[0];
    expect(task.kind === "task" && task.items.map((v) => v.at)).toEqual([
      4, 3, 2, 1,
    ]);
    expect(task.kind === "task" && task.cause).toBe("sum up");
  });

  it("shows what is written after a task ends as a line of its own", () => {
    const start = version({ at: 1, by: "loa", cause: "sum up", task: "start" });
    const end = version({ at: 2, by: "loa", task: "end" });
    const later = version({ at: 3, by: "loa" });
    const rows = historyRows([later, end, start]);
    expect(rows.map((r) => r.kind)).toEqual(["one", "task"]);
  });

  it("keeps a task that has not ended as its one line, the newest version first", () => {
    const start = version({ at: 1, by: "loa", cause: "sum up", task: "start" });
    const mid = version({ at: 2, by: "loa" });
    const rows = historyRows([mid, start]);
    expect(rows).toHaveLength(1);
    expect(rows[0].kind === "task" && rows[0].items[0]).toBe(mid);
  });
});

describe("the history", () => {
  it("says there are no versions yet", () => {
    open([]);
    expect(screen.getByText("historyNone")).toBeVisible();
  });

  it("lists the versions newest first with who wrote and when, and shows the newest against the one before", () => {
    open([v1, v2]);
    const list = screen.getAllByRole("listitem");
    expect(within(list[0]).getByText("Minji, Loa")).toBeVisible();
    expect(within(list[1]).getByText("Minji")).toBeVisible();
    expect(screen.getByText("one changed")).toBeVisible();
    expect(screen.getByText("added")).toHaveClass("bg-emerald-500/15");
    expect(screen.getByText("one changed")).toHaveClass("bg-amber-500/15");
    expect(screen.getByText("to go")).toHaveClass("line-through");
  });

  it("shows an older version in the page behind, and goes back to the page when closed", async () => {
    const { preview, unmount } = open([v1, v2]);
    expect(preview).toHaveBeenLastCalledWith(null);
    await userEvent.click(screen.getAllByRole("button", { name: /Minji/ })[1]);
    expect(preview).toHaveBeenLastCalledWith(v1);
    unmount();
    expect(preview).toHaveBeenLastCalledWith(null);
  });

  it("brings an older version back, says so and closes", async () => {
    const { a, close } = open([v1, v2]);
    await userEvent.click(screen.getAllByRole("button", { name: /Minji/ })[1]);
    await userEvent.click(
      screen.getByRole("button", { name: "restoreVersion" }),
    );
    expect(a.restore).toHaveBeenCalledWith(v1.at);
    expect(a.notify).toHaveBeenCalledWith("history.restoredToast");
    expect(close).toHaveBeenCalled();
  });

  it("names the newest version, and offers no restore for it", async () => {
    const { a } = open([v1, v2]);
    expect(screen.queryByRole("button", { name: "restoreVersion" })).toBeNull();
    await userEvent.type(
      screen.getByRole("textbox", { name: "history.name" }),
      "Launch",
    );
    await userEvent.click(screen.getByRole("button", { name: "history.name" }));
    expect(a.name).toHaveBeenCalledWith(v2.at, "Launch");
  });

  it("names nothing from a blank name", async () => {
    const { a } = open([v1, v2]);
    await userEvent.click(screen.getByRole("button", { name: "history.name" }));
    expect(a.name).not.toHaveBeenCalled();
  });

  it("takes back one writer's changes since the version shown, and the pages under it with the version", async () => {
    const { a } = open([v1, v2], { hasChildren: true });
    await userEvent.click(screen.getAllByRole("button", { name: /Minji/ })[1]);
    await userEvent.click(screen.getByRole("button", { name: "more" }));
    await userEvent.click(
      screen.getByRole("menuitem", { name: "history.revertAuthor who=Loa" }),
    );
    expect(a.takeBack).toHaveBeenCalledWith("loa", v1.at);
    expect(a.notify).toHaveBeenCalledWith("history.revertedToast who=Loa");

    await userEvent.click(screen.getAllByRole("button", { name: /Minji/ })[1]);
    await userEvent.click(screen.getByRole("button", { name: "more" }));
    await userEvent.click(
      screen.getByRole("menuitem", { name: "history.restoreTree" }),
    );
    expect(a.restore).toHaveBeenCalledWith(v1.at, { tree: true });
  });

  it("folds a task's versions under one line until it is opened, and shows the page as it was before the task", async () => {
    const before = version({
      at: at(30),
      blocks: [{ id: "x", type: "p", text: "before", by: "me" }],
    });
    const start = version({
      at: at(20),
      by: "loa",
      authors: ["loa"],
      cause: "sum up",
      task: "start",
      blocks: before.blocks,
    });
    const end = version({
      at: at(10),
      by: "loa",
      authors: ["loa"],
      task: "end",
      blocks: [
        { id: "x", type: "p", text: "before", by: "me" },
        { id: "n", type: "p", text: "by the bot", by: "loa" },
      ],
    });
    open([before, start, end]);
    expect(screen.getByText(/sum up/)).toBeVisible();
    expect(screen.getByText("by the bot")).toHaveClass("bg-emerald-500/15");
    const unfold = screen.getByRole("button", { name: "history.unfold" });
    expect(unfold).toHaveAttribute("aria-expanded", "false");
    await userEvent.click(unfold);
    expect(
      screen.getByRole("button", { name: "history.fold" }),
    ).toHaveAttribute("aria-expanded", "true");
  });
});

describe("a page's versions through the port", () => {
  const portFor = (over: Partial<CoworkPort> = {}) =>
    ({
      listVersions: vi.fn(async () => [v1]),
      nameVersion: vi.fn(async () => {}),
      revertPage: vi.fn(async () => ({}) as never),
      takeBackChanges: vi.fn(async () => ({}) as never),
      ...over,
    }) as unknown as CoworkPort;

  it("reads the versions only while the history is open", async () => {
    const port = portFor();
    const { result, rerender } = renderHook(
      ({ open }) => useVersions(port, "p", open, () => {}),
      { initialProps: { open: false } },
    );
    expect(port.listVersions).not.toHaveBeenCalled();
    rerender({ open: true });
    await waitFor(() => expect(result.current.versions).toEqual([v1]));
    expect(port.listVersions).toHaveBeenCalledWith("p");
  });

  it("asks the port for each change and reads the list again", async () => {
    const port = portFor();
    const { result } = renderHook(() => useVersions(port, "p", true, () => {}));
    await waitFor(() => expect(result.current.versions).toHaveLength(1));
    await act(async () => {
      result.current.actions.name(5, "Named");
      result.current.actions.restore(5, { tree: true });
      result.current.actions.takeBack("loa", 5);
    });
    expect(port.nameVersion).toHaveBeenCalledWith("p", 5, "Named");
    expect(port.revertPage).toHaveBeenCalledWith("p", 5, { tree: true });
    expect(port.takeBackChanges).toHaveBeenCalledWith("p", "loa", 5);
    await waitFor(() => expect(port.listVersions).toHaveBeenCalledTimes(4));
  });

  it("holds the fault the port answers with, and reads the list again", async () => {
    const port = portFor({
      revertPage: vi.fn(async () => {
        throw new Error("refused");
      }),
    });
    const { result } = renderHook(() => useVersions(port, "p", true, () => {}));
    await waitFor(() => expect(result.current.versions).toHaveLength(1));
    await act(async () => {
      result.current.actions.restore(5);
    });
    await waitFor(() => expect(port.listVersions).toHaveBeenCalledTimes(2));
    expect(result.current.fault?.message).toBe("refused");
  });
});
