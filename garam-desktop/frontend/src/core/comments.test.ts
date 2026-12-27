import { expect, test, vi } from "vitest";

import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import { type CommentCalls, commentPort, type ReplyCalls } from "./comments";

const comment = (id: string, over: Partial<document.Comment> = {}) =>
  ({
    id,
    thread: id,
    author: "owner",
    name: "Sam",
    bot: false,
    body: id,
    at: "2026-12-22T09:00:00Z",
    ...over,
  }) as unknown as document.Comment;

const listOf = (
  ...threads: { id: string; unshared?: true }[]
): document.CommentList =>
  ({
    threads: threads.map(({ id, unshared }) => ({
      id,
      first: comment(id),
      count: 1,
      lastAt: "2026-12-22T09:00:00Z",
      ...(unshared && { unshared }),
    })),
    comments: threads.map(({ id }) => comment(id)),
    version: 1,
    revision: 1,
  }) as unknown as document.CommentList;

const replies: ReplyCalls = {
  reply: async () => "",
  keepReply: async () => {},
  dropReply: async () => {},
};

const calls = (over: Partial<CommentCalls> = {}) => ({
  list: vi.fn(
    over.list ??
      (async () => listOf({ id: "mine", unshared: true }, { id: "copys" })),
  ),
  add: vi.fn(over.add ?? (async () => comment("new"))),
  change: vi.fn(async () => comment("mine")),
  remove: vi.fn(async () => {}),
  setAside: vi.fn(async () => {}),
});

const open = () => {};

test("a change states the side the list answered, and none for what no list named", async () => {
  const core = calls();
  const port = commentPort(core, replies, "", open);
  await port.listComments("p");

  await port.deleteComment("p", "mine");
  await port.deleteComment("p", "copys");
  await port.deleteComment("p", "unnamed");

  expect(core.remove.mock.calls).toEqual([
    [{ space: "", page: "p", unshared: true }, "mine"],
    [{ space: "", page: "p", unshared: false }, "copys"],
    [{ space: "", page: "p" }, "unnamed"],
  ]);
});

test("a conversation no list has named is looked for in the lists, and then asked with what they said", async () => {
  const core = calls({
    list: async (_on, query) =>
      query.resolved || query.thread
        ? listOf({ id: "done", unshared: true })
        : listOf(),
  });
  const port = commentPort(core, replies, "", open);

  await port.listComments("p", { thread: "done" });

  expect(core.list.mock.calls.map(([on, query]) => [on, query])).toEqual([
    [{ space: "", page: "p" }, {}],
    [{ space: "", page: "p" }, { resolved: true }],
    [{ space: "", page: "p", unshared: true }, { thread: "done" }],
  ]);
});

test("a conversation no list names is asked without a side", async () => {
  const core = calls({ list: async () => listOf() });
  const port = commentPort(core, replies, "", open);

  await port.listComments("p", { thread: "gone" });

  expect(core.list.mock.calls.at(-1)).toEqual([
    { space: "", page: "p" },
    { thread: "gone" },
  ]);
});

test("an organization's page is asked with no side", async () => {
  const core = calls();
  const port = commentPort(core, replies, "acme", open);

  await port.listComments("p", { thread: "mine" });
  await port.deleteComment("p", "mine");

  expect(core.list.mock.calls).toEqual([
    [{ space: "acme", page: "p" }, { thread: "mine" }],
  ]);
  expect(core.remove.mock.calls).toEqual([
    [{ space: "acme", page: "p" }, "mine"],
  ]);
});

test.each([
  ["this PC alone", true],
  ["the copy", false],
])(
  "a new conversation is changed where its answer says it is kept: %s",
  async (_, held) => {
    const core = calls({
      add: async () => comment("new", held ? { unshared: true } : {}),
    });
    const port = commentPort(core, replies, "", open);

    await port.addComment("p", { body: "Hi" });
    await port.deleteComment("p", "new");

    expect(core.remove).toHaveBeenCalledWith(
      { space: "", page: "p", unshared: held },
      "new",
    );
  },
);

test("a whole list's first page says what it left out, and no other read does", async () => {
  const left = { code: "cowork.copy_missing", status: 404 };
  const told = vi.fn();
  const core = calls({
    list: async () => ({ ...listOf(), copyUnread: left, nextPageToken: "n" }),
  });
  const port = commentPort(core, replies, "", open, told);

  await port.listComments("p");
  await port.listComments("p", { after: "n" });

  expect(told.mock.calls).toEqual([["p", { copy: left }]]);
});

test("a comments file that does not open is told where the list fails for it", async () => {
  const told = vi.fn();
  const refusal = Object.assign(new Error("damaged"), {
    cause: { code: "cowork.comments_damaged" },
  });
  const core = calls({
    list: async () => {
      throw refusal;
    },
  });
  const port = commentPort(core, replies, "", open, told);

  await expect(port.listComments("p")).rejects.toThrow("damaged");

  expect(told).toHaveBeenCalledWith("p", {
    own: { code: "cowork.comments_damaged", status: null },
  });
});

test("a comment holds the look its bot was picked with", async () => {
  const look = { color: "rose", tool: "pencil" };
  const said = comment("mine", { author: "grn:naru", bot: true, look });
  const core = calls({
    list: async () => ({ ...listOf({ id: "mine" }), comments: [said] }),
  });
  const port = commentPort(core, replies, "", open);

  const { comments } = await port.listComments("p");

  expect(comments[0].by).toMatchObject({ id: "grn:naru", bot: true, look });
});
