import {
  act,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createRef } from "react";
import { describe, expect, it, vi } from "vitest";

import { byId, makePage, mount } from "../../../testing/cowork";
import { Blocks } from "../../blocks/blocks";
import type { Block, Page, Role } from "../../port/model";
import type { CoworkPort } from "../../port/port";
import { PageView, type PageActions } from "../page-view";
import type { TemplateCard } from "../templates";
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
  // Writes the views, as another operation of the port does: over the
  // page's version too.
  const writeView = (view: Page["view"]) => {
    kept = {
      ...kept,
      view,
      collection: view !== "list",
      version: kept.version + 1,
    };
    return kept;
  };
  // Another writer puts a line on the page.
  const writeOther = (text: string) => {
    kept = {
      ...kept,
      blocks: [{ id: "theirs", type: "p", text, by: "them" }],
      version: kept.version + 1,
    };
  };
  const port = {
    getPage: async () => kept,
    roleOn: async () => role,
    listShares: async () => [],
    openLive: () => ({ close: () => {} }),
    changePage,
  } as unknown as CoworkPort;
  return { port, changePage, writeView, writeOther, kept: () => kept };
}

const putBack = vi.fn();
type Make = Parameters<NonNullable<PageActions["starts"]>["gather"]>[0];
type Gathering = (
  p: ReturnType<typeof usePage>,
  make: Make,
  layout?: "table" | "board",
) => Promise<() => void>;
// Writes the view the page already has, and what follows it.
const gather = vi.fn<Gathering>(async (p, make) => {
  await p.afterSaves(async () => p.page as Page, make);
  return putBack;
});

function Screen({
  port,
  templates,
  apply,
  takesLines = true,
  gathering = gather,
  foldering,
  editor = false,
}: {
  port: CoworkPort;
  templates?: TemplateCard[];
  apply?: (id: string) => void;
  takesLines?: boolean;
  gathering?: Gathering;
  // What makes the page a folder; none where it cannot be one.
  foldering?: Gathering;
  // The lines are drawn by the editor, to be typed in.
  editor?: boolean;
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
    ...(takesLines && {
      starts: {
        write: p.write,
        gather: (make, layout) => gathering(p, make, layout),
        ...(foldering && { folder: (make) => foldering(p, make) }),
      },
    }),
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
      body={(blocks, readOnly) =>
        editor ? (
          <Blocks
            page={{ ...(p.page as Page), blocks }}
            readOnly={readOnly}
            titleOf={() => undefined}
            actions={{
              go: none,
              setBlocks: p.setBlocks,
              setView: none,
              createPage: async () => "",
              pickPage: none,
              focusTitle: none,
            }}
            botActions={{
              bots: [],
              ask: none,
              takeBack: none,
              taskStart: () => undefined,
            }}
          />
        ) : (
          <p data-testid="body">
            {blocks.map((b) => `${b.type}:${b.text}`).join("|")}
          </p>
        )
      }
      inside={() => null}
    />
  );
}

const offered = () => screen.queryByText("builtinTemplates");
const mine = () => screen.getByRole("region", { name: "ownTemplates" });
const press = (name: string) =>
  userEvent.click(screen.getByRole("button", { name }));
const takeBack = () =>
  fireEvent.keyDown(document.body, { code: "KeyZ", ctrlKey: true });
const body = () => screen.getByTestId("body").textContent;
const title = () => screen.getByRole("textbox", { name: "title" }).textContent;

const FOUR = [
  "template.meeting",
  "template.project",
  "template.folder",
  "template.weekly",
];
const seeAll = () => press("allTemplates");

describe("the built-in templates", () => {
  it("offers the four on an empty page until something is written", async () => {
    mount(<Screen port={server().port} foldering={gather} editor />);
    await waitFor(() => expect(offered()).not.toBeNull());
    for (const name of FOUR)
      expect(screen.getByRole("button", { name })).toBeVisible();
    expect(screen.queryByRole("button", { name: "template.todo" })).toBeNull();
    await seeAll();
    expect(screen.getByRole("button", { name: "template.todo" })).toBeVisible();
    const line = screen.getByRole("textbox", { name: "block.p" });
    line.textContent = "x";
    fireEvent.input(line);
    await waitFor(() => expect(offered()).toBeNull());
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

  it("leaves Ctrl+Z to the browser after writing that was undone by hand", async () => {
    const s = server({ title: "Mine" });
    mount(<Screen port={s.port} />);
    await waitFor(() => expect(offered()).not.toBeNull());
    await press("template.weekly");
    await waitFor(() => expect(s.kept().blocks).toHaveLength(6));
    const field = screen.getByRole("textbox", { name: "title" });
    for (const written of ["Mine, again", "Mine"]) {
      field.textContent = written;
      fireEvent.input(field);
      await waitFor(() => expect(s.kept().title).toBe(written));
    }
    expect(takeBack()).toBe(true);
    expect(s.kept().blocks).toHaveLength(6);
  });

  it("shows the pages inside for a to-do, and Ctrl+Z puts the views back", async () => {
    gather.mockClear();
    putBack.mockClear();
    const s = server({ title: "Mine" });
    mount(<Screen port={s.port} />);
    await waitFor(() => expect(offered()).not.toBeNull());
    await seeAll();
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

  // A view write that waits to be let through, over the page's version.
  const slowly = (s: ReturnType<typeof server>) => {
    let release = () => {};
    const held = new Promise<void>((done) => (release = done));
    const started = vi.fn();
    const gathering = vi.fn<Gathering>(async (p, make) => {
      await p.afterSaves(async () => {
        const over = s.kept().version;
        started();
        await held;
        if (s.kept().version !== over) throw new Error("stale view");
        return s.writeView("table");
      }, make);
      return putBack;
    });
    return { gathering, started, release: () => release() };
  };

  it("keeps the templates and says why where the views cannot be written", async () => {
    const s = server();
    const gathering = vi
      .fn<Gathering>(gather.getMockImplementation() as Gathering)
      .mockRejectedValueOnce(new Error("The server said no."));
    mount(<Screen port={s.port} gathering={gathering} />);
    await waitFor(() => expect(offered()).not.toBeNull());
    await press("template.project");
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "templateFailed",
    );
    expect(offered()).not.toBeNull();
    expect(s.changePage).not.toHaveBeenCalled();
    expect(body()).toBe("p:");

    await press("template.project");
    await waitFor(() => expect(s.kept().version).toBe(2));
    expect(screen.queryByRole("alert")).toBeNull();
    expect(offered()).toBeNull();
  });

  it("writes no view while what was typed cannot be kept", async () => {
    const s = server();
    s.changePage.mockRejectedValue(new Error("offline"));
    const wrote = vi.fn(async () => s.writeView("table"));
    mount(
      <Screen
        port={s.port}
        gathering={async (p, make) => {
          await p.afterSaves(wrote, make);
          return putBack;
        }}
      />,
    );
    await waitFor(() => expect(offered()).not.toBeNull());
    const field = screen.getByRole("textbox", { name: "title" });
    field.textContent = "Mine";
    fireEvent.input(field);
    await seeAll();
    await press("template.todo");
    expect(await screen.findByRole("alert")).toBeVisible();
    expect(wrote).not.toHaveBeenCalled();
    expect(offered()).not.toBeNull();
  });

  it("sends what is typed while the views are written after them", async () => {
    const s = server();
    const view = slowly(s);
    mount(<Screen port={s.port} gathering={view.gathering} />);
    await waitFor(() => expect(offered()).not.toBeNull());
    await press("template.project");
    await waitFor(() => expect(view.started).toHaveBeenCalled());
    const field = screen.getByRole("textbox", { name: "title" });
    field.textContent = "Mine";
    fireEvent.input(field);
    expect(s.changePage).not.toHaveBeenCalled();
    view.release();
    await waitFor(() => expect(s.kept().blocks).toHaveLength(8));
    expect(s.kept().title).toBe("Mine");
    expect(s.kept().view).toBe("table");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("keeps a line another wrote as the view was written", async () => {
    const s = server();
    mount(
      <Screen
        port={s.port}
        gathering={async (p, make) => {
          await p.afterSaves(async () => {
            s.writeOther("theirs");
            return s.writeView("table");
          }, make);
          return putBack;
        }}
      />,
    );
    await waitFor(() => expect(offered()).not.toBeNull());
    await press("template.project");
    await waitFor(() => expect(s.changePage).toHaveBeenCalled());
    expect(s.kept().blocks.at(-1)?.text).toBe("theirs");
    expect(s.kept().blocks).toHaveLength(9);
  });

  it("finishes on a page the person leaves as the view is written", async () => {
    const s = server();
    const view = slowly(s);
    const { unmount } = mount(
      <Screen port={s.port} gathering={view.gathering} />,
    );
    await waitFor(() => expect(offered()).not.toBeNull());
    await press("template.project");
    await waitFor(() => expect(view.started).toHaveBeenCalled());
    unmount();
    view.release();
    await waitFor(() => expect(s.kept().blocks).toHaveLength(8));
    expect(s.kept().title).toBe("template.project");
    expect(s.kept().view).toBe("table");
  });

  it("applies once where a template is pressed twice", async () => {
    const s = server();
    const view = slowly(s);
    mount(<Screen port={s.port} gathering={view.gathering} />);
    await waitFor(() => expect(offered()).not.toBeNull());
    await press("template.project");
    await press("template.project");
    await press("template.meeting");
    view.release();
    await waitFor(() => expect(s.kept().blocks).toHaveLength(8));
    expect(view.gathering).toHaveBeenCalledTimes(1);
    expect(s.changePage).toHaveBeenCalledTimes(1);
  });

  it("lets go of Ctrl+Z once a view was changed since", async () => {
    putBack.mockClear();
    const s = server({ title: "Mine" });
    let adopt: (page: Page) => void = () => {};
    mount(
      <Screen
        port={s.port}
        gathering={async (p) => {
          adopt = p.adopt;
          await p.afterSaves(async () => s.writeView("table"));
          return putBack;
        }}
      />,
    );
    await waitFor(() => expect(offered()).not.toBeNull());
    await seeAll();
    await press("template.todo");
    await waitFor(() => expect(offered()).toBeNull());
    act(() => adopt(s.writeView("board")));
    // Changed back, it stays let go of.
    act(() => adopt(s.writeView("table")));
    expect(takeBack()).toBe(true);
    expect(putBack).not.toHaveBeenCalled();
  });

  it("puts the app's own before the four, the rest behind one line", async () => {
    const apply = vi.fn();
    const five = [1, 2, 3, 4, 5].map((n) => ({
      id: `own${n}`,
      name: `Own ${n}`,
    }));
    mount(<Screen port={server().port} templates={five} apply={apply} />);
    await waitFor(() => expect(offered()).not.toBeNull());
    const regions = screen.getAllByRole("region").map((r) => r.ariaLabel);
    expect(regions).toEqual(["ownTemplates", "builtinTemplates"]);
    expect(within(mine()).getAllByRole("button")).toHaveLength(5);
    expect(screen.queryByRole("button", { name: "Own 5" })).toBeNull();
    await seeAll();
    await press("Own 5");
    expect(apply).toHaveBeenCalledWith("own5");
  });

  it("offers a folder only where the page can be one", async () => {
    mount(<Screen port={server().port} />);
    await waitFor(() => expect(offered()).not.toBeNull());
    expect(
      screen.queryByRole("button", { name: "template.folder" }),
    ).toBeNull();
  });

  it("makes the page a folder and names it, and Ctrl+Z takes it back", async () => {
    putBack.mockClear();
    const s = server();
    const foldering = vi.fn<Gathering>(async (p, make) => {
      await p.afterSaves(async () => p.page as Page, make);
      return putBack;
    });
    mount(<Screen port={s.port} foldering={foldering} />);
    await waitFor(() => expect(offered()).not.toBeNull());
    await press("template.folder");
    await waitFor(() => expect(s.kept().title).toBe("template.folder"));
    expect(foldering).toHaveBeenCalledTimes(1);
    expect(body()).toBe("p:");
    takeBack();
    await waitFor(() => expect(putBack).toHaveBeenCalledTimes(1));
  });

  it("opens a project as a board and a to-do as a table", async () => {
    for (const [name, layout] of [
      ["template.project", "board"],
      ["template.todo", "table"],
    ]) {
      gather.mockClear();
      const { unmount } = mount(<Screen port={server().port} />);
      await waitFor(() => expect(offered()).not.toBeNull());
      if (name === "template.todo") await seeAll();
      await press(name);
      await waitFor(() => expect(gather).toHaveBeenCalledTimes(1));
      expect(gather.mock.calls[0][2]).toBe(layout);
      unmount();
    }
  });

  // The column is the wider one the cards stand in, and stays so as they
  // leave, so the first letter typed moves nothing.
  it("keeps the width of a page opened blank once something is written", async () => {
    const column = () => document.querySelector("article")!.className;
    mount(<Screen port={server().port} editor />);
    await waitFor(() => expect(offered()).not.toBeNull());
    expect(column()).toContain("max-w-250");
    const line = screen.getByRole("textbox", { name: "block.p" });
    line.textContent = "x";
    fireEvent.input(line);
    await waitFor(() => expect(offered()).toBeNull());
    expect(column()).toContain("max-w-250");
  });
});
