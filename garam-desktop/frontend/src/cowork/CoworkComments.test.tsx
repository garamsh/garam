import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import type { CommentCalls } from "../core/comments";
import { Cowork } from "./Cowork";
import { type CoworkSpace, NodeType } from "../core/coworkCore";
import { coworkNode, fakeCowork } from "../testing/stubCowork";
import { taskCalls, type TaskCalls } from "../core/tasks";
import { PageTasksFrame } from "../tasks/PageTasksFrame";

// jsdom lays nothing out, so nothing resizes.
vi.stubGlobal(
  "ResizeObserver",
  class {
    observe() {}
    unobserve() {}
    disconnect() {}
  },
);

vi.stubGlobal("matchMedia", (query: string) => ({
  matches: false,
  media: query,
  addEventListener: () => {},
  removeEventListener: () => {},
}));

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const said = {
  id: "c1",
  thread: "c1",
  author: "owner",
  name: "Sam",
  bot: false,
  body: "Ship it on Friday",
  at: "2026-12-22T09:00:00Z",
};

const conversations = (over: object = {}) =>
  ({
    threads: [
      {
        id: "c1",
        first: said,
        count: 1,
        lastAt: said.at,
        unshared: true,
      },
    ],
    comments: [said],
    version: 1,
    revision: 1,
    ...over,
  }) as unknown as document.CommentList;

const comments = (list: CommentCalls["list"]): CommentCalls => ({
  list,
  add: vi.fn(),
  change: vi.fn(),
  remove: vi.fn(),
  setAside: vi.fn(),
});

const tasks: TaskCalls = {
  ...taskCalls,
  pageTasks: async () => [],
  drafts: async () => [],
  reply: async () => "",
  keepReply: async () => {},
  dropReply: async () => {},
};

const sample = () =>
  fakeCowork([coworkNode("Readme", NodeType.NodePage, { body: "There." })]);

const page = (
  space: CoworkSpace,
  list: CommentCalls["list"],
  opening?: { id: string; comment?: string },
) =>
  render(
    <Cowork
      openLink={() => {}}
      account="grn:user:sam"
      core={{ coworkSpace: () => space, comments: comments(list), tasks }}
      taskFrame={(of) => <PageTasksFrame {...of} open={() => {}} />}
      space=""
      title="You"
      opening={opening ?? { id: "n-Readme" }}
    />,
  );

const opened = () => screen.findByRole("textbox", { name: "Title" });
const unread = (code: string) => ({ code, status: 404 });
const button = (name: string) => screen.findByRole("button", { name });

test("a page opened at a comment shows its conversation", async () => {
  page(sample(), async () => conversations(), {
    id: "n-Readme",
    comment: "c1",
  });

  const window = await screen.findByRole("dialog", { name: "Comments" });
  expect(await within(window).findByText("Ship it on Friday")).toBeTruthy();
  expect(within(window).getByRole("textbox", { name: "Reply" })).toBeTruthy();
});

test.each([
  ["a page never shared", false, true],
  ["a page shared from this PC", true, false],
])(
  "signed out, a task is offered of a comment on %s: %s",
  async (_, shared, offered) => {
    const space = sample();
    space.sharing = async () => {
      throw new Error("signed out");
    };
    space.shared = async () => shared;
    page(space, async () => conversations(), {
      id: "n-Readme",
      comment: "c1",
    });

    const window = await screen.findByRole("dialog", { name: "Comments" });
    await within(window).findByText("Ship it on Friday");
    await waitFor(() =>
      expect(
        !!within(window).queryByRole("button", { name: "Create task" }),
      ).toBe(offered),
    );
  },
);

test("a missing copy is said in a line, what was read stays, and the sharing is forgotten only once confirmed", async () => {
  const forgetShare = vi.fn(async () => {});
  const space: CoworkSpace = { ...sample(), forgetShare };
  page(space, async () =>
    conversations({ copyUnread: unread("cowork.copy_missing") }),
  );
  await opened();

  expect(
    await screen.findByText(/The shared copy’s comments could not be read/),
  ).toBeTruthy();
  fireEvent.click(screen.getByTitle("Comments"));
  expect(await screen.findByText("Ship it on Friday")).toBeTruthy();

  fireEvent.click(await button("Forget the sharing"));
  const ask = within(await screen.findByRole("alertdialog"));
  expect(
    ask.getByText(
      /do not forget it here: sign in with that account and end the sharing/,
    ),
  ).toBeTruthy();
  fireEvent.click(ask.getByRole("button", { name: "Cancel" }));
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  expect(forgetShare).not.toHaveBeenCalled();

  fireEvent.click(await button("Forget the sharing"));
  fireEvent.click(
    within(await screen.findByRole("alertdialog")).getByRole("button", {
      name: "Forget the sharing",
    }),
  );
  await waitFor(() => expect(forgetShare).toHaveBeenCalledWith("n-Readme"));
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
});

test("a copy another account shared offers no forgetting", async () => {
  const space: CoworkSpace = { ...sample(), forgetShare: vi.fn() };
  page(space, async () =>
    conversations({
      copyUnread: {
        code: "cowork.other_account",
        account: "Kim",
        status: null,
      },
    }),
  );
  await opened();

  expect(await screen.findByText(/Sign in as Kim/)).toBeTruthy();
  expect(
    screen.queryByRole("button", { name: "Forget the sharing" }),
  ).toBeNull();
});

test("a comments file that does not open is moved aside only once confirmed, and the comments are read anew", async () => {
  let damaged = true;
  const setAsideComments = vi.fn(async () => {
    damaged = false;
  });
  const space: CoworkSpace = { ...sample(), setAsideComments };
  page(space, async () =>
    damaged
      ? conversations({
          threads: [],
          comments: [],
          ownUnread: unread("cowork.comments_damaged"),
        })
      : conversations(),
  );
  await opened();

  expect(
    await screen.findByText(/The comments on this PC could not be read/),
  ).toBeTruthy();
  fireEvent.click(await button("Move it aside and start over"));
  const ask = within(await screen.findByRole("alertdialog"));
  expect(ask.getByText(/renamed, not deleted/)).toBeTruthy();
  expect(setAsideComments).not.toHaveBeenCalled();
  fireEvent.click(
    ask.getByRole("button", { name: "Move it aside and start over" }),
  );

  await waitFor(() =>
    expect(
      screen.queryByText(/The comments on this PC could not be read/),
    ).toBeNull(),
  );
  expect(setAsideComments).toHaveBeenCalledWith("n-Readme");
});

test("the first share says that the comments made before are not shared", async () => {
  const space = sample();
  const set = space.setShares;
  space.setShares = async (id, shares) => ({
    ...(await set(id, shares)),
    earlierComments: true,
  });
  page(space, async () => conversations());
  await opened();
  expect(screen.queryByText("Earlier comments are not shared.")).toBeNull();

  fireEvent.click(await screen.findByRole("button", { name: /^Share/ }));
  const dialog = within(await screen.findByRole("dialog"));
  fireEvent.change(dialog.getByLabelText("Add people, bots or teams"), {
    target: { value: "Bob" },
  });
  fireEvent.click(dialog.getByRole("button", { name: /Bob/ }));

  expect(
    await screen.findByText("Earlier comments are not shared."),
  ).toBeTruthy();
});

test.each([
  ["reading who it is shared with", "sharing"],
  ["ending its share", "setShares"],
] as const)("a page another account shared says so on %s", async (_, call) => {
  const space = sample();
  const refusal = new Error("another account", {
    cause: { code: "cowork.other_account", params: { account: "Kim" } },
  });
  const failing = async () => {
    throw refusal;
  };
  if (call === "sharing") space.sharing = failing;
  else {
    const shared = await space.setShares("n-Readme", [
      { recipient: "grn:acme/iam/user/bob", role: "edit" as never },
    ]);
    space.sharing = async () => shared;
    space.setShares = failing;
  }
  page(space, async () => conversations());
  await opened();

  if (call === "setShares") {
    fireEvent.click(await screen.findByRole("button", { name: /^Share/ }));
    const dialog = within(await screen.findByRole("dialog"));
    fireEvent.keyDown(dialog.getByRole("button", { name: /^edit/ }), {
      key: "Enter",
    });
    fireEvent.click(await screen.findByRole("menuitem", { name: /Remove/ }));
  }

  expect(await screen.findByText(/Sign in as Kim/)).toBeTruthy();
});
