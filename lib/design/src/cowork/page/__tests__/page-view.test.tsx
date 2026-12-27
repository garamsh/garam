import {
  act,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createRef, useState, type ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";

import {
  byId,
  expectTouchSized,
  makePage,
  mount,
} from "../../../testing/cowork";
import { CollectionContext } from "../../blocks/block-line";
import type { Page, PropDef, Role } from "../../port/model";
import type { SaveState } from "../header";
import { PageView, type PageActions } from "../page-view";
import { MORE_LIMIT } from "../more";

const actions = (): PageActions => ({
  go: vi.fn(),
  setTitle: vi.fn(),
  setBlocks: vi.fn(),
  showView: vi.fn(),
  setValue: vi.fn(),
  handTo: vi.fn(),
  addOption: vi.fn(),
  addProp: vi.fn(),
  renameProp: vi.fn(),
  removeProp: vi.fn(),
  trash: vi.fn(),
  duplicate: vi.fn(),
  saveTemplate: vi.fn(),
  applyTemplate: vi.fn(),
  setShare: vi.fn(),
  setOrgRole: vi.fn(),
  setPublicLink: vi.fn(),
  retrySave: vi.fn(),
  resolveSave: vi.fn(),
  toggleChat: vi.fn(),
});

const top = makePage("top", { title: "Plans" });
const page = makePage("page", {
  parent: "top",
  title: "Kickoff",
  by: "minji",
  at: Date.now() - 5 * 60_000,
  blocks: [{ id: "b1", type: "p", text: "hello", by: "me" }],
});

function view(
  over: {
    role?: Role | null;
    save?: SaveState;
    history?: boolean;
    here?: string[];
    a?: PageActions;
    sheet?: Parameters<typeof PageView>[0]["sheet"];
    sharesUnread?: () => void;
    at?: Partial<Page>;
    inside?: Page[];
    templates?: { id: string; name: string }[];
    notice?: ReactNode;
    more?: Partial<Parameters<typeof PageView>[0]>;
  } = {},
) {
  const a = over.a ?? actions();
  const openHistory = vi.fn();
  const shown = { ...page, ...over.at };
  // Gives the page definitions of its own, as the port does once it has
  // taken them.
  let give: (own: PropDef[]) => void = () => {};
  function Holding({
    children,
  }: {
    children: (own: Page["own"]) => ReactNode;
  }) {
    const [own, setOwn] = useState(shown.own);
    give = setOwn;
    return children(own);
  }
  const draw = (own: Page["own"]) => (
    <PageView
      page={{ ...shown, own }}
      notice={over.notice}
      pages={byId(top, shown, ...(over.inside ?? []))}
      sheet={over.sheet ?? []}
      role={over.role === undefined ? "manage" : over.role}
      orgDefault="edit"
      owner="me"
      save={over.save ?? "saved"}
      here={over.here ?? []}
      chats={3}
      chatOpen={false}
      preview={null}
      openHistory={over.history === false ? undefined : openHistory}
      closePreview={() => {}}
      templates={over.templates ?? []}
      titleRef={createRef<HTMLDivElement>()}
      sharesUnread={over.sharesUnread}
      actions={a}
      body={(blocks) => <p>{blocks.map((b) => b.text).join(" ")}</p>}
      inside={() => <p>inside</p>}
      {...over.more}
    />
  );
  const utils = mount(<Holding>{draw}</Holding>);
  return {
    ...utils,
    a,
    openHistory,
    give: (own: PropDef[]) => act(() => give(own)),
  };
}

// Every line of the open menu in order, a switch among them.
const menuLines = () =>
  [...document.querySelectorAll("[role^=menuitem]")].map((i) => i.textContent);

const openMore = async () => {
  await userEvent.click(screen.getByRole("button", { name: "more" }));
  return screen.getAllByRole("menuitem");
};

describe("the page header", () => {
  it("shows the path above the page, the page, its save state and who changed it last", () => {
    view();
    const path = screen.getByRole("navigation", { name: "path" });
    expect(within(path).getByRole("button", { name: "Plans" })).toBeVisible();
    expect(path).toHaveTextContent("Kickoff");
    expect(screen.getByRole("status", { name: "" })).toHaveTextContent(
      "save.saved",
    );
    expect(
      screen.getByRole("button", {
        name: /editedBy who=Minji when=minutesAgo n=5/,
      }),
    ).toBeVisible();
  });

  it("goes to a page on the path when it is pressed", async () => {
    const { a } = view();
    await userEvent.click(screen.getByRole("button", { name: "Plans" }));
    expect(a.go).toHaveBeenCalledWith("top");
  });

  it("names who else is here, leaving out the person themselves and any repeat", () => {
    view({ here: ["me", "minji", "minji", "loa"] });
    expect(screen.getByTitle("hereNow who=Minji, Loa")).toBeVisible();
  });

  it("offers a retry only where the save failed, and the retry asks again", async () => {
    const { a, unmount } = view({ save: "saved" });
    expect(screen.queryByRole("button", { name: "save.retry" })).toBeNull();
    unmount();
    const failed = view({ save: "failed" });
    await userEvent.click(screen.getByRole("button", { name: "save.retry" }));
    expect(failed.a.retrySave).toHaveBeenCalledTimes(1);
    expect(a.retrySave).not.toHaveBeenCalled();
  });

  it("offers the two ways out of a conflict, and each says which it keeps", async () => {
    const { a } = view({ save: "conflict" });
    expect(screen.getByRole("status")).toHaveTextContent("save.conflict");
    expect(screen.queryByRole("button", { name: "save.retry" })).toBeNull();
    await userEvent.click(
      screen.getByRole("button", { name: "save.keepMine" }),
    );
    await userEvent.click(
      screen.getByRole("button", { name: "save.keepTheirs" }),
    );
    expect(a.resolveSave).toHaveBeenNthCalledWith(1, "mine");
    expect(a.resolveSave).toHaveBeenNthCalledWith(2, "theirs");
  });

  it.each(["denied", "stale", "offline"] as const)(
    "says a save was %s in its own words, with the retry",
    async (save) => {
      const { a } = view({ save });
      expect(screen.getByRole("status")).toHaveTextContent(`save.${save}`);
      await userEvent.click(screen.getByRole("button", { name: "save.retry" }));
      expect(a.retrySave).toHaveBeenCalledTimes(1);
    },
  );

  it("says what became of the writing that is not saved", () => {
    const failed = view({ save: "offline", more: { kept: "kept" } });
    expect(screen.getByRole("status")).toHaveTextContent("draft.kept");
    failed.unmount();
    view({ save: "saved", more: { kept: "kept" } });
    expect(screen.getByRole("status")).not.toHaveTextContent("draft.kept");
  });

  it("keeps the header one line, saying the short of why where the words are kept", () => {
    view({ save: "offline", more: { kept: "kept" } });
    const status = screen.getByRole("status");
    expect(status).toHaveTextContent("save.failed · draft.kept");
    expect(screen.getByTitle("save.offline · draft.kept")).toBeVisible();
    expect(status.parentElement).toHaveClass("@lg:flex-nowrap");
    expect(status).toHaveClass("min-w-0");
  });

  it("shows the writing that has no place, to copy or discard", async () => {
    const discard = vi.fn();
    view({
      more: { unplaced: [{ title: "Mine", lines: ["one", "two"], discard }] },
    });
    expect(screen.getByRole("textbox", { name: "draft.left" })).toHaveValue(
      "Mine\none\ntwo",
    );
    expect(screen.getByRole("button", { name: "draft.copy" })).toBeVisible();
    await userEvent.click(
      screen.getByRole("button", { name: "draft.discard" }),
    );
    expect(discard).toHaveBeenCalled();
  });

  it("opens the page's conversation from the header", async () => {
    const { a } = view();
    const chat = screen.getByRole("button", { name: /chat.aboutPage/ });
    expect(chat).toHaveTextContent("3");
    await userEvent.click(chat);
    expect(a.toggleChat).toHaveBeenCalledTimes(1);
  });

  it("says who the page's grants reach on the Share button", () => {
    view();
    expect(screen.getByRole("button", { name: /^share/ })).toHaveTextContent(
      "share.everyone",
    );
  });

  it("says share once where the grants could not be read", () => {
    view({ sharesUnread: () => {} });
    expect(screen.getByRole("button", { name: /^share/ }).textContent).toBe(
      "share",
    );
  });
});

const widthStore = (kept: string[] = []) => ({
  read: vi.fn((id: string) => kept.includes(id)),
  write: vi.fn(),
});
const pin = { id: "pin", label: "favourite", key: "p", run: vi.fn() };

describe("the ⋯ menu", () => {
  it("holds at most five entries, whoever the person is", async () => {
    view({ role: "manage" });
    const items = await openMore();
    expect(items.length).toBeGreaterThan(0);
    expect(items.length).toBeLessThanOrEqual(MORE_LIMIT);
  });

  it("holds the favourite, the wide view, the versions, the template and the trash", async () => {
    view({ role: "edit", more: { moreExtra: [pin], widths: widthStore() } });
    await openMore();
    expect(menuLines()).toEqual([
      "favourite",
      "wide",
      "history",
      "saveTemplate",
      "toTrash",
    ]);
  });

  it("leaves a reader only what reads", async () => {
    view({ role: "view", more: { moreExtra: [pin], widths: widthStore() } });
    await userEvent.click(screen.getByRole("button", { name: "more" }));
    expect(menuLines()).toEqual(["favourite", "wide", "history"]);
  });

  it("runs an entry's own command when it is chosen", async () => {
    const run = vi.fn();
    view({ more: { moreExtra: [{ ...pin, run }] } });
    await openMore();
    await userEvent.click(screen.getByRole("menuitem", { name: "favourite" }));
    expect(run).toHaveBeenCalledTimes(1);
  });

  it("takes the page to the trash from the menu", async () => {
    const { a } = view();
    await openMore();
    await userEvent.click(screen.getByRole("menuitem", { name: "toTrash" }));
    expect(a.trash).toHaveBeenCalledTimes(1);
  });

  it("answers a key of its own to each entry: Ctrl Alt and the entry's letter", () => {
    const { a, openHistory } = view();
    fireEvent.keyDown(window, { code: "KeyD", ctrlKey: true, altKey: true });
    expect(a.duplicate).toHaveBeenCalledTimes(1);
    fireEvent.keyDown(window, { code: "KeyH", ctrlKey: true, altKey: true });
    expect(openHistory).toHaveBeenCalledTimes(1);
  });

  it("runs nothing on Ctrl Alt and a key that is no letter", () => {
    const widths = widthStore();
    view({ more: { widths } });
    fireEvent.keyDown(window, { code: "Minus", ctrlKey: true, altKey: true });
    expect(widths.write).not.toHaveBeenCalled();
  });

  it("shows the pages inside as a list, a table, a board or a calendar on Ctrl Alt 1 to 4", () => {
    const { a } = view();
    for (const [digit, shown] of [
      [1, "list"],
      [2, "table"],
      [3, "board"],
      [4, "calendar"],
    ] as const) {
      fireEvent.keyDown(window, {
        code: `Digit${digit}`,
        ctrlKey: true,
        altKey: true,
      });
      expect(a.showView).toHaveBeenLastCalledWith(shown);
    }
  });

  it("answers a reader no key that changes the page, and still shows it another way", () => {
    const { a } = view({ role: "view" });
    fireEvent.keyDown(window, { code: "KeyD", ctrlKey: true, altKey: true });
    fireEvent.keyDown(window, { code: "Digit2", ctrlKey: true, altKey: true });
    expect(a.duplicate).not.toHaveBeenCalled();
    expect(a.showView).toHaveBeenCalledWith("table");
  });

  it("keeps no history entry where the app keeps no history", async () => {
    view({ history: false });
    const items = await openMore();
    expect(items.map((i) => i.textContent).join()).not.toContain("history");
  });
});

describe("what a reader sees", () => {
  it("names the role and whom to ask for more, and leaves the title unwritable", () => {
    view({ role: "comment" });
    expect(screen.getByText("readOnly role=role.comment")).toBeVisible();
    expect(screen.getByText("readOnlyWhy who=Me")).toBeVisible();
    expect(screen.getByRole("textbox", { name: "title" })).toHaveAttribute(
      "contenteditable",
      "false",
    );
  });

  it("asks the manager the page names before the owner", () => {
    mount(
      <PageView
        page={makePage("g", {
          share: [{ who: "minji", role: "manage" }],
        })}
        pages={{}}
        sheet={[]}
        role="view"
        orgDefault="view"
        owner="me"
        save="saved"
        here={[]}
        chats={0}
        chatOpen={false}
        preview={null}
        closePreview={() => {}}
        templates={[]}
        titleRef={createRef<HTMLDivElement>()}
        actions={actions()}
        body={() => null}
        inside={() => null}
      />,
      { viewer: "loa" },
    );
    expect(screen.getByText("readOnlyWhy who=Minji")).toBeVisible();
  });

  it("writes the title for one who may edit", () => {
    const { a } = view({ role: "edit" });
    expect(screen.getByRole("textbox", { name: "title" })).toHaveAttribute(
      "contenteditable",
      "true",
    );
    expect(a.setTitle).not.toHaveBeenCalled();
  });
});

describe("the wide view", () => {
  const wide = () => screen.getByRole("menuitemcheckbox", { name: "wide" });
  const open = () =>
    userEvent.click(screen.getByRole("button", { name: "more" }));

  it("widens the page, keeps the choice for it, and writes nothing to it", async () => {
    const widths = widthStore();
    const { a, container } = view({ more: { widths } });
    const article = container.querySelector("article")!;
    expect(article.className).toContain("max-w-[40.5rem]");
    await open();
    expect(wide()).toHaveAttribute("aria-checked", "false");
    await userEvent.click(wide());
    expect(article.className).toContain("max-w-none");
    expect(widths.write).toHaveBeenCalledWith("page", true);
    expect(a.setTitle).not.toHaveBeenCalled();
    expect(a.setBlocks).not.toHaveBeenCalled();
    await open();
    expect(wide()).toHaveAttribute("aria-checked", "true");
  });

  it("opens a page wide where it was left so", () => {
    const { container } = view({ more: { widths: widthStore(["page"]) } });
    expect(container.querySelector("article")!.className).toContain(
      "max-w-none",
    );
  });

  it("is not offered where the app keeps no widths", async () => {
    view();
    await open();
    expect(screen.queryByRole("menuitemcheckbox")).toBeNull();
  });
});

describe("what a page is sent out as", () => {
  const run = vi.fn();
  const shareExtra = [{ id: "export", label: "Export", key: "e", run }];
  const share = async () => {
    await userEvent.click(screen.getByRole("button", { name: /^share/ }));
    return screen.findByRole("dialog");
  };

  it("is in the Share dialog, a reader's too, and not in the ⋯", async () => {
    view({ role: "view", more: { shareExtra } });
    const items = await openMore();
    const words = items.map((i) => i.textContent).join();
    expect(words).not.toMatch(/asMarkdown|Export/);
    await userEvent.keyboard("{Escape}");
    await userEvent.click(
      within(await share()).getByRole("button", { name: "Export" }),
    );
    expect(run).toHaveBeenCalled();
  });

  it("opens the Markdown text from the Share dialog", async () => {
    view();
    await userEvent.click(
      within(await share()).getByRole("button", { name: "asMarkdown" }),
    );
    expect(await screen.findByRole("dialog")).toHaveTextContent("asMarkdown");
    expect(screen.queryByText("share.about")).toBeNull();
  });

  it("stays in the ⋯ of a page that is not shared", async () => {
    view({ more: { shareable: false, shareExtra } });
    const items = await openMore();
    const words = items.map((i) => i.textContent).join();
    expect(words).toContain("asMarkdown");
    expect(words).toContain("Export");
  });

  it("has no Markdown where the page has no lines", async () => {
    view({ more: { textless: true, shareExtra } });
    const dialog = await share();
    expect(
      within(dialog).queryByRole("button", { name: "asMarkdown" }),
    ).toBeNull();
    expect(within(dialog).getByRole("button", { name: "Export" })).toBeTruthy();
  });
});

describe("the touch size", () => {
  it("gives every press on the header and the page 44px with a finger", async () => {
    const { container } = view({
      save: "failed",
      here: ["minji"],
      sheet: [{ id: "s", name: "Status", kind: "status" }],
      at: { values: { s: "doing" } },
    });
    expectTouchSized(container);
    await userEvent.click(screen.getByRole("button", { name: "more" }));
    expectTouchSized(document.body);
  });
});

describe("what an app leaves out or adds", () => {
  it("shows the app's footer and ⋯ items, and no line for what it lacks", async () => {
    const run = vi.fn();
    const a: PageActions = {
      ...actions(),
      saveTemplate: undefined,
      setOrgRole: undefined,
      setPublicLink: undefined,
    };
    mount(
      <PageView
        page={page}
        pages={byId(top, page)}
        sheet={[]}
        role="manage"
        owner=""
        save="saved"
        here={[]}
        chats={0}
        chatOpen={false}
        preview={null}
        closePreview={() => {}}
        templates={[]}
        titleRef={createRef<HTMLDivElement>()}
        actions={a}
        body={() => <p>body</p>}
        inside={() => null}
        footer={<p>comments here</p>}
        moreExtra={[{ id: "export", label: "Export", key: "e", run }]}
        restrictable={false}
        shareNote="a copy is kept on the server"
      />,
    );
    const user = userEvent.setup();
    expect(screen.getByText("comments here")).toBeTruthy();

    await user.keyboard("{Control>}{Alt>}[KeyE]{/Alt}{/Control}");
    expect(run).toHaveBeenCalled();
    await user.keyboard("{Control>}{Alt>}[KeyS]{/Alt}{/Control}");

    await user.click(screen.getByRole("button", { name: /share/i }));
    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByText("a copy is kept on the server"),
    ).toBeTruthy();
    expect(within(dialog).queryAllByRole("checkbox")).toHaveLength(0);
    expect(within(dialog).queryAllByRole("listitem")).toHaveLength(0);
  });
});

describe("the page's properties", () => {
  const sheet: PropDef[] = [
    { id: "status", name: "Status", kind: "status" },
    { id: "assignee", name: "Assignee", kind: "person" },
    { id: "due", name: "Due", kind: "date" },
    { id: "who", name: "Watchers", kind: "people" },
  ];
  const names = () =>
    screen.queryAllByRole("term").map((term) => term.textContent);
  const focused = () => document.activeElement as HTMLElement;

  it("lists the ones with a value and no other", () => {
    view({ sheet, at: { values: { due: { start: "2026-12-24" }, who: [] } } });
    expect(names()).toEqual(["Due"]);
  });

  it("lists nothing on a page without a value, and offers to add one", () => {
    view({ sheet });
    expect(names()).toEqual([]);
    expect(screen.getByRole("button", { name: /addProperty/ })).toBeVisible();
  });

  it("keeps the status and the assignee of a task in sight", () => {
    view({ sheet, at: { values: { assignee: "minji" } } });
    expect(names()).toEqual(["Status", "Assignee"]);
  });

  it("is reached and filled from the keyboard", async () => {
    const { a } = view({ sheet });
    const user = userEvent.setup();
    screen.getByRole("textbox", { name: "title" }).focus();
    await user.tab();
    await user.tab();
    expect(screen.getByRole("button", { name: /addProperty/ })).toHaveFocus();
    await user.keyboard("{Enter}");
    await user.keyboard("{Enter}");
    await waitFor(() => expect(names()).toEqual(["Status"]));
    const value = screen.getByRole("button", { name: "empty" });
    await waitFor(() => expect(value).toHaveFocus());
    await user.keyboard("{Enter}");
    await user.click(screen.getByRole("menuitem", { name: "status.doing" }));
    expect(a.setValue).toHaveBeenCalledWith("status", "doing");
  });

  it("defines a new one from the same menu", async () => {
    const { a } = view({ sheet });
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /addProperty/ }));
    await user.click(screen.getByRole("menuitem", { name: "newProperty" }));
    const field = await screen.findByRole("textbox", { name: "propertyName" });
    expect(field).toHaveFocus();
    await user.keyboard("Budget{Enter}");
    expect(a.addProp).toHaveBeenCalledWith("Budget", expect.anything());
  });

  const budget: PropDef = { id: "budget", name: "Budget", kind: "text" };
  const define = async (user: ReturnType<typeof userEvent.setup>) => {
    await user.click(screen.getByRole("button", { name: /addProperty/ }));
    await user.click(screen.getByRole("menuitem", { name: "newProperty" }));
    await screen.findByRole("textbox", { name: "propertyName" });
    await user.keyboard("Budget{Enter}");
  };
  const row = () => document.querySelector('[data-prop="budget"]');

  it("shows the one just added and takes the focus to it", async () => {
    const { give } = view({ sheet });
    await define(userEvent.setup());
    give([budget]);
    expect(names()).toEqual(["Budget"]);
    await waitFor(() => expect(row()).toContainElement(focused()));
  });

  it("leaves the focus where a person went before it arrived", async () => {
    const { give } = view({ sheet });
    const user = userEvent.setup();
    await define(user);
    const title = screen.getByRole("textbox", { name: "title" });
    await user.click(title);
    give([budget]);
    expect(names()).toEqual(["Budget"]);
    expect(title).toHaveFocus();
  });

  it("takes no focus where the name was kept by pressing elsewhere", async () => {
    const { a, give } = view({ sheet });
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /addProperty/ }));
    await user.click(screen.getByRole("menuitem", { name: "newProperty" }));
    await screen.findByRole("textbox", { name: "propertyName" });
    await user.keyboard("Budget");
    const title = screen.getByRole("textbox", { name: "title" });
    await user.click(title);
    expect(a.addProp).toHaveBeenCalledWith("Budget", expect.anything());
    give([budget]);
    expect(names()).toEqual(["Budget"]);
    expect(title).toHaveFocus();
  });

  it("waits no longer for one whose adding failed", async () => {
    const a = actions();
    vi.mocked(a.addProp!).mockResolvedValue(false);
    const { give } = view({ sheet, a });
    await define(userEvent.setup());
    await act(async () => {});
    give([budget]);
    expect(names()).toEqual([]);
    expect(row()).toBeNull();
  });

  it("lists the page's own after the parent's, and the parent's where both have an ID", () => {
    view({
      sheet,
      at: {
        own: [
          { id: "budget", name: "Budget", kind: "text" },
          { id: "due", name: "My due", kind: "date" },
        ],
        values: { budget: "none", due: { start: "2026-12-24" } },
      },
    });
    expect(names()).toEqual(["Due", "Budget"]);
  });

  it("offers a reader none to add", () => {
    view({ sheet, role: "view" });
    expect(screen.queryByRole("button", { name: /addProperty/ })).toBeNull();
  });

  it("lists a name for each value, and keeps adding one outside the list", () => {
    view({ sheet, at: { values: { status: "doing" } } });
    const add = screen.getByRole("button", { name: /addProperty/ });
    expect(add.closest("dl")).toBeNull();
    const list = screen.getByRole("term").closest("dl")!;
    expect(list.querySelectorAll("dd")).toHaveLength(
      list.querySelectorAll("dt").length,
    );
  });
});

describe("a page just made", () => {
  const blank = {
    blocks: [{ id: "b", type: "p" as const, text: "", by: "me" }],
  };
  const templates = [{ id: "t", name: "Minutes" }];

  it("shows no pages inside until it holds one", () => {
    const { unmount } = view({ at: blank });
    expect(screen.queryByText("inside")).toBeNull();
    unmount();
    view({ at: blank, inside: [makePage("kid", { parent: "page" })] });
    expect(screen.getByText("inside")).toBeVisible();
  });

  it("shows them where a view was put on the page", () => {
    view({ at: { ...blank, collection: true } });
    expect(screen.getByText("inside")).toBeVisible();
  });

  it("offers the app's templates until the first character", () => {
    const { unmount } = view({ at: blank, templates });
    expect(screen.getByRole("button", { name: "Minutes" })).toBeVisible();
    unmount();
    view({
      at: { blocks: [{ ...blank.blocks[0], text: "a" }] },
      templates,
    });
    expect(screen.queryByRole("button", { name: "Minutes" })).toBeNull();
  });
});

it("keeps the skills' page's name and the page itself", async () => {
  view({ at: { reserved: "skills" }, role: "manage" });
  expect(screen.getByRole("textbox", { name: "title" })).toHaveAttribute(
    "aria-readonly",
    "true",
  );
  expect(screen.queryByText("Kickoff")).toBeNull();
  const items = await openMore();
  expect(items.map((i) => i.textContent).join()).not.toMatch(/trash/i);
});

it("calls the skills' page above by the screen's word", () => {
  view({
    at: { parent: "k" },
    inside: [makePage("k", { title: "kept", reserved: "skills" })],
  });
  const path = screen.getByRole("navigation", { name: "path" });
  expect(within(path).getByRole("button", { name: "skills" })).toBeVisible();
  expect(path).not.toHaveTextContent("kept");
});

it("draws what the app says above the title", () => {
  view({ notice: <p>above</p> });
  expect(
    screen
      .getByText("above")
      .compareDocumentPosition(screen.getByRole("textbox", { name: "title" })),
  ).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
});

describe("where the pages inside are drawn", () => {
  const child = makePage("child", { parent: "page", title: "Notes" });
  const drawnWith = (blocks: Page["blocks"]) =>
    mount(
      <PageView
        page={{ ...page, blocks }}
        pages={byId(top, { ...page, blocks }, child)}
        sheet={[]}
        role="manage"
        orgDefault="edit"
        owner="me"
        save="saved"
        here={[]}
        chats={0}
        chatOpen={false}
        preview={null}
        closePreview={() => {}}
        templates={[]}
        titleRef={createRef<HTMLDivElement>()}
        actions={actions()}
        body={() => (
          <div data-testid="body">
            <CollectionContext.Consumer>
              {(inside) =>
                blocks.some((b) => b.type === "collection") && inside
              }
            </CollectionContext.Consumer>
          </div>
        )}
        inside={() => <p>inside</p>}
      />,
    );
  const here = { id: "c", type: "collection" as const, text: "", by: "me" };

  it("is below the body where no line places them", () => {
    drawnWith(page.blocks);
    expect(screen.getByText("inside").closest("section")).not.toBeNull();
  });

  it("is at the line that places them, and once", () => {
    drawnWith([...page.blocks, here]);
    expect(
      screen.getByTestId("body").contains(screen.getByText("inside")),
    ).toBe(true);
  });
});

describe("the head of a folder", () => {
  const bare = {
    folder: true,
    blocks: [{ id: "b1", type: "p" as const, text: "", by: "me" }],
  };
  const changed = () => screen.getByRole("button", { name: /editedBy/ });
  const quiet = "pointer:opacity-0";

  it("shows who changed it and the offer to write only when pointed at", () => {
    view({ at: bare });
    const line = changed().parentElement!;
    expect(line).toHaveClass(quiet);
    expect(line).toContainElement(
      screen.getByRole("button", { name: "folder.writeAbout" }),
    );
  });

  it("keeps a reader's line in sight", () => {
    view({ at: bare, role: "view" });
    expect(changed().parentElement).not.toHaveClass(quiet);
  });

  it("leaves a page's line in sight", () => {
    view();
    expect(changed().parentElement).not.toHaveClass(quiet);
    expect(screen.getByRole("textbox", { name: "title" })).toHaveClass(
      "page-title",
    );
  });

  it("titles a folder a step under a page", () => {
    view({ at: bare });
    expect(screen.getByRole("textbox", { name: "title" })).toHaveClass(
      "screen-title",
    );
  });
});
