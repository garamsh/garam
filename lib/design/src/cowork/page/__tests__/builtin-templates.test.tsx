import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createRef } from "react";
import { describe, expect, it, vi } from "vitest";

import { byId, makePage, mount } from "../../../testing/cowork";
import type { Block, Page, Role } from "../../port/model";
import type { CoworkPort } from "../../port/port";
import { PageView, type PageActions } from "../page-view";
import { usePage } from "../use-page";

const empty: Block = { id: "b", type: "p", text: "", by: "me" };

// A server that keeps what it is written, one version a write.
function server(at: Partial<Page> = {}, role: Role = "edit") {
  let kept = makePage("p", { title: "", blocks: [empty], version: 1, ...at });
  const changePage = vi.fn(
    async (_id: string, change: Partial<Page>, over: number) => {
      if (over !== kept.version) throw new Error("stale");
      kept = { ...kept, ...change, version: over + 1 };
      return kept;
    },
  );
  const port = {
    getPage: async () => kept,
    roleOn: async () => role,
    listShares: async () => [],
    openLive: () => ({ close: () => {} }),
    changePage,
  } as unknown as CoworkPort;
  return { port, changePage, kept: () => kept };
}

const own = [
  { id: "mine", name: "My template" },
  { id: "other", name: "Another" },
];

const putBack = vi.fn();
const gather = vi.fn(async () => putBack);

function Screen({
  port,
  templates,
  apply,
  takesLines = true,
}: {
  port: CoworkPort;
  templates?: typeof own;
  apply?: (id: string) => void;
  takesLines?: boolean;
}) {
  const p = usePage(port, "p");
  if (!p.page) return null;
  const none = () => {};
  const actions: PageActions = {
    go: none,
    setTitle: p.setTitle,
    setBlocks: p.setBlocks,
    showView: none,
    setValue: none,
    handTo: none,
    addOption: () => "",
    renameProp: none,
    removeProp: none,
    trash: none,
    duplicate: none,
    applyTemplate: apply ?? none,
    ...(takesLines && { starts: { write: p.write, gather } }),
    setShare: none,
    retrySave: none,
    resolveSave: none,
    toggleChat: none,
  };
  return (
    <PageView
      page={p.page}
      pages={byId(p.page)}
      sheet={[]}
      role={p.role}
      owner="me"
      save={p.save}
      here={[]}
      chats={0}
      chatOpen={false}
      preview={null}
      closePreview={none}
      templates={templates}
      titleRef={createRef<HTMLDivElement>()}
      actions={actions}
      body={(blocks) => (
        <p data-testid="body">
          {blocks.map((b) => `${b.type}:${b.text}`).join("|")}
        </p>
      )}
      inside={() => null}
    />
  );
}

const offered = () => screen.queryByText("fromTemplate");
const list = () => screen.getByText("fromTemplate").parentElement!;
const press = (name: string) =>
  userEvent.click(screen.getByRole("button", { name }));
const takeBack = () =>
  fireEvent.keyDown(document.body, { code: "KeyZ", ctrlKey: true });
const body = () => screen.getByTestId("body").textContent;
const title = () => screen.getByRole("textbox", { name: "title" }).textContent;

const FOUR = [
  "template.meeting",
  "template.todo",
  "template.project",
  "template.weekly",
];

describe("the built-in templates", () => {
  it("offers the four on an empty page until something is written", async () => {
    mount(<Screen port={server().port} />);
    await waitFor(() => expect(offered()).not.toBeNull());
    for (const name of FOUR)
      expect(screen.getByRole("button", { name })).toBeVisible();
    const field = screen.getByRole("textbox", { name: "title" });
    field.textContent = "x";
    fireEvent.input(field);
    // A title leaves them; a line written takes them away.
    expect(offered()).not.toBeNull();
  });

  it("offers none once the page has words", async () => {
    mount(<Screen port={server({ blocks: [{ ...empty, text: "a" }] }).port} />);
    await screen.findByTestId("body");
    expect(offered()).toBeNull();
  });

  it("offers none to a person who may only view or comment", async () => {
    for (const role of ["view", "comment"] as const) {
      const { unmount } = mount(<Screen port={server({}, role).port} />);
      await screen.findByTestId("body");
      expect(offered()).toBeNull();
      unmount();
    }
  });

  it("offers none where the page takes no lines", async () => {
    mount(<Screen port={server().port} takesLines={false} />);
    await screen.findByTestId("body");
    expect(offered()).toBeNull();
  });

  it("writes the lines and the name as one change, and Ctrl+Z takes it back", async () => {
    const s = server();
    mount(<Screen port={s.port} />);
    await waitFor(() => expect(offered()).not.toBeNull());
    await press("template.meeting");
    await waitFor(() => expect(s.kept().version).toBe(2));
    expect(s.changePage).toHaveBeenCalledTimes(1);
    expect(s.kept().title).toBe("template.meeting");
    expect(s.kept().blocks.map((b) => b.type)).toEqual([
      "p",
      "h2",
      "p",
      "h2",
      "p",
      "h2",
      "todo",
    ]);
    expect(offered()).toBeNull();

    takeBack();
    await waitFor(() => expect(s.kept().version).toBe(3));
    expect(s.kept().title).toBe("");
    expect(body()).toBe("p:");
    expect(offered()).not.toBeNull();
  });

  it("leaves a title that is there", async () => {
    const s = server({ title: "Mine" });
    mount(<Screen port={s.port} />);
    await waitFor(() => expect(offered()).not.toBeNull());
    await press("template.weekly");
    await waitFor(() => expect(s.kept().version).toBe(2));
    expect(title()).toBe("Mine");
  });

  it("shows the pages inside for a to-do, and Ctrl+Z puts the views back", async () => {
    gather.mockClear();
    putBack.mockClear();
    const s = server({ title: "Mine" });
    mount(<Screen port={s.port} />);
    await waitFor(() => expect(offered()).not.toBeNull());
    await press("template.todo");
    expect(gather).toHaveBeenCalledTimes(1);
    // Nothing of the body or the title is written.
    expect(s.changePage).not.toHaveBeenCalled();
    takeBack();
    await waitFor(() => expect(putBack).toHaveBeenCalledTimes(1));
  });

  it("leaves Ctrl+Z to the browser once something was written since", async () => {
    const s = server({ title: "Mine" });
    mount(<Screen port={s.port} />);
    await waitFor(() => expect(offered()).not.toBeNull());
    await press("template.weekly");
    const field = screen.getByRole("textbox", { name: "title" });
    field.textContent = "Mine, again";
    fireEvent.input(field);
    await waitFor(() => expect(s.kept().title).toBe("Mine, again"));
    expect(takeBack()).toBe(true);
    expect(s.kept().blocks).toHaveLength(6);
  });

  it("puts the app's own after the four, behind one line", async () => {
    const apply = vi.fn();
    mount(<Screen port={server().port} templates={own} apply={apply} />);
    await waitFor(() => expect(offered()).not.toBeNull());
    expect(screen.queryByRole("button", { name: "My template" })).toBeNull();
    // The ⋯ of the header goes by the same word, so the line is found
    // among the templates.
    await userEvent.click(within(list()).getByRole("button", { name: "more" }));
    const rows = within(list()).getAllByRole("button");
    expect([...rows].map((b) => b.textContent)).toEqual([
      ...FOUR,
      "My template",
      "Another",
    ]);
    await press("My template");
    expect(apply).toHaveBeenCalledWith("mine");
  });
});
