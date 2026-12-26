import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, test, vi } from "vitest";

import { type SkillsEnv, SkillsProvider } from "../env";
import { SkillLibrary } from "../library";
import type { LibraryPort, OwnSkill, PublicSkill } from "../library-port";

type Preview = NonNullable<LibraryPort["preview"]>;

afterEach(cleanup);

class Stale extends Error {}

const env: SkillsEnv = {
  t: (word, values) => [word, ...Object.values(values ?? {})].join(" "),
  why: (error) => (error as Error).message,
  stale: (error) => error instanceof Stale,
  when: (at) => at,
};

const open = (of: Partial<PublicSkill> = {}): PublicSkill => ({
  id: "p1",
  version: 2,
  sha256: "aaa",
  name: "minutes",
  summary: "writes up a meeting",
  body: "Write <b>bold</b> notes",
  categories: ["docs"],
  left: 0,
  author: "octo",
  repository: "https://github.com/octo/skills",
  path: "minutes",
  commit: "0123456789abcdef",
  license: { spdx: "MIT", text: "Permission is granted" },
  ...of,
});

const own = (of: Partial<OwnSkill> = {}): OwnSkill => ({
  id: "o1",
  sha256: "s1",
  name: "replies",
  summary: "answers mail",
  body: "one\ntwo",
  origin: { kind: "own" },
  bots: "all",
  ...of,
});

const read = (items: PublicSkill[], asOf = new Date().toISOString()) => ({
  public: items,
  publicAsOf: asOf,
  organization: [],
});

function library(of: Partial<LibraryPort> = {}) {
  const port = {
    browse: vi.fn(async () => read([open()])),
    add: vi.fn(async () => undefined),
    mine: vi.fn(async (): Promise<OwnSkill[]> => []),
    bots: vi.fn(async () => [{ id: "b1", name: "Momo", about: "" }]),
    orgs: vi.fn(async () => [
      { id: "g1", name: "Garam", teams: [{ id: "t1", name: "Sales" }] },
    ]),
    ...of,
  };
  render(
    <SkillsProvider env={env}>
      <SkillLibrary port={port as LibraryPort} />
    </SkillsProvider>,
  );
  return port;
}

const button = (name: string) => screen.findByRole("button", { name });

const show = async (user: ReturnType<typeof userEvent.setup>) =>
  user.click(await button("minutes"));

describe("the list", () => {
  test("says when there is no skill", async () => {
    library({ browse: async () => read([]) });
    expect(await screen.findByText("library.none")).toBeVisible();
  });

  test("tells a list never read from an empty one, and reads it", async () => {
    const user = userEvent.setup();
    const browse = vi
      .fn()
      .mockResolvedValueOnce({ public: [], organization: [] })
      .mockResolvedValue(read([open()]));
    const reread = vi.fn(async () => {});
    library({ browse, reread });
    expect(await screen.findByText("library.unread")).toBeVisible();
    expect(screen.queryByText("library.none")).toBeNull();
    await user.click(await button("library.reread"));
    expect(reread).toHaveBeenCalledOnce();
    expect(await button("minutes")).toBeVisible();
    expect(screen.queryByText("library.unread")).toBeNull();
  });

  test("says why it could not be read, and reads again", async () => {
    const user = userEvent.setup();
    const browse = vi
      .fn()
      .mockRejectedValueOnce(new Error("down"))
      .mockResolvedValue(read([open()]));
    library({ browse });
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "skills.failed down",
    );
    await user.click(await button("skills.retry"));
    expect(await button("minutes")).toBeVisible();
  });

  test("says that a search found nothing", async () => {
    const user = userEvent.setup();
    library();
    await button("minutes");
    await user.type(screen.getByRole("searchbox"), "zzz");
    expect(screen.getByText("library.noMatch")).toBeVisible();
    expect(screen.queryByRole("button", { name: "minutes" })).toBeNull();
  });

  test("finds by category and draws a long name", async () => {
    const user = userEvent.setup();
    const long = "a".repeat(100);
    library({
      browse: async () =>
        read([open(), open({ id: "p2", name: long, categories: ["mail"] })]),
    });
    await button(long);
    await user.click(await button("library.category.mail"));
    expect(screen.queryByRole("button", { name: "minutes" })).toBeNull();
    expect(screen.getByRole("button", { name: long })).toHaveClass("truncate");
  });

  test("cuts a group to three until asked", async () => {
    const user = userEvent.setup();
    library({
      browse: async () =>
        read(["1", "2", "3", "4"].map((id) => open({ id, name: `s${id}` }))),
    });
    await button("s1");
    expect(screen.queryByRole("button", { name: "s4" })).toBeNull();
    await user.click(await button("library.more"));
    expect(screen.getByRole("button", { name: "s4" })).toBeVisible();
  });

  test("on the web says where the person's skills are", async () => {
    const user = userEvent.setup();
    library({ mine: undefined, bots: undefined });
    await user.click(await screen.findByRole("tab", { name: "library.mine" }));
    expect(screen.getByText("library.mine.desktop")).toBeVisible();
    expect(screen.queryByRole("button", { name: "library.new" })).toBeNull();
  });
});

describe("one public skill", () => {
  test("shows the text bare, the source and the licence", async () => {
    const user = userEvent.setup();
    library();
    await show(user);
    expect(screen.getByText("Write <b>bold</b> notes")).toBeVisible();
    expect(screen.getByText("library.unchecked")).toBeVisible();
    expect(screen.getByRole("link", { name: "octo" })).toHaveAttribute(
      "href",
      "https://github.com/octo/skills/tree/0123456789abcdef/minutes",
    );
    await user.click(await button("library.license"));
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Permission is granted",
    );
  });

  test("draws no link to another host", async () => {
    const user = userEvent.setup();
    library({
      browse: async () =>
        read([open({ repository: "https://github.com.evil.test/x" })]),
    });
    await show(user);
    expect(screen.queryByRole("link", { name: "octo" })).toBeNull();
  });

  test.each([
    [0, 0],
    [1, 1],
  ])("says what was left out, %i", async (left, lines) => {
    const user = userEvent.setup();
    library({ browse: async () => read([open({ left })]) });
    await show(user);
    expect(screen.queryAllByText("library.left 1")).toHaveLength(lines);
  });

  test("cannot be added from a list a day old", async () => {
    const user = userEvent.setup();
    const old = new Date(Date.now() - 25 * 60 * 60 * 1000).toISOString();
    library({ browse: async () => read([open()], old) });
    await show(user);
    expect(await button("library.add")).toBeDisabled();
    expect(screen.getByText("library.old")).toBeVisible();
  });

  test("is added by the keyboard alone", async () => {
    const user = userEvent.setup();
    const port = library();
    (await button("minutes")).focus();
    await user.keyboard("{Enter}");
    (await button("library.add")).focus();
    await user.keyboard("{Enter}");
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("library.unchecked")).toBeVisible();
    within(dialog)
      .getAllByRole("radio", { name: /library.who.allBots/ })[0]
      .focus();
    await user.keyboard(" ");
    within(dialog).getByRole("button", { name: "library.add" }).focus();
    await user.keyboard("{Enter}");
    expect(port.add).toHaveBeenCalledWith({
      source: { kind: "public", id: "p1", version: 2 },
      sha256: "aaa",
      to: { bots: "all" },
    });
  });

  test("is added to the teams chosen", async () => {
    const user = userEvent.setup();
    const port = library();
    await show(user);
    await user.click(await button("library.add"));
    const dialog = await screen.findByRole("dialog");
    const add = within(dialog).getByRole("button", { name: "library.add" });
    await user.click(
      await within(dialog).findByRole("radio", {
        name: "library.who.someTeams",
      }),
    );
    expect(add).toBeDisabled();
    expect(within(dialog).getByText("library.who.told")).toBeVisible();
    await user.click(within(dialog).getByRole("button", { name: "Sales" }));
    await user.click(add);
    expect(port.add).toHaveBeenCalledWith(
      expect.objectContaining({
        to: { org: "g1", target: { teams: ["t1"] } },
      }),
    );
  });

  test("offers no organization the person may not apply", async () => {
    const user = userEvent.setup();
    library({ orgs: async () => [] });
    await show(user);
    await user.click(await button("library.add"));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).queryByText("library.who.org Garam")).toBeNull();
    expect(within(dialog).getAllByRole("radio")).toHaveLength(2);
  });

  test("offers no add where there is nowhere to add it", async () => {
    const user = userEvent.setup();
    library({ bots: undefined, mine: undefined, orgs: undefined });
    await button("minutes");
    expect(screen.queryByRole("button", { name: "library.add" })).toBeNull();
    await show(user);
    expect(screen.queryByRole("button", { name: "library.add" })).toBeNull();
    expect(await screen.findByText("library.mine.desktop")).toBeVisible();
  });

  test("shows the new text where the old one was refused", async () => {
    const user = userEvent.setup();
    const browse = vi
      .fn()
      .mockResolvedValueOnce(read([open()]))
      .mockResolvedValue(read([open({ sha256: "bbb", body: "newer text" })]));
    library({
      browse,
      add: async () => {
        throw new Stale();
      },
    });
    await show(user);
    await user.click(await button("library.add"));
    const dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getAllByRole("radio", {
        name: /library.who.allBots/,
      })[0],
    );
    await user.click(
      within(dialog).getByRole("button", { name: "library.add" }),
    );
    expect(await screen.findByText("newer text")).toBeVisible();
    expect(screen.getByRole("status")).toHaveTextContent("skills.apply.moved");
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("a new skill", () => {
  test("from GitHub asks which, then shows its text", async () => {
    const user = userEvent.setup();
    const preview = vi.fn(async (source: Parameters<Preview>[0]) =>
      source.kind === "github" && source.path
        ? {
            ref: {
              kind: "github" as const,
              url: "u",
              path: source.path,
            },
            sha256: "c",
            left: 0,
            name: "found",
            summary: "",
            body: "read me",
            origin: { kind: "github" as const, commit: "abcdef012345" },
          }
        : { choose: ["a", "b"] },
    );
    library({ preview });
    await user.click(await button("library.new"));
    await user.click(
      await screen.findByRole("menuitem", { name: "library.new.github" }),
    );
    await user.type(
      screen.getByRole("textbox", { name: "library.github.address" }),
      "https://github.com/a/b",
    );
    await user.click(await button("library.github.read"));
    await user.click(await screen.findByRole("radio", { name: "b" }));
    await user.click(await button("library.github.read"));
    expect(await screen.findByText("read me")).toBeVisible();
    expect(screen.getByText("abcdef0")).toBeVisible();
    expect(screen.getByText("library.unchecked")).toBeVisible();
  });

  test("is written and saved", async () => {
    const user = userEvent.setup();
    const save = vi.fn(async () => undefined);
    library({ save });
    await user.click(await button("library.new"));
    expect(screen.queryByRole("menuitem", { name: /new.file/ })).toBeNull();
    await user.click(
      await screen.findByRole("menuitem", { name: "library.new.write" }),
    );
    await user.type(
      screen.getByRole("textbox", { name: "skills.new.name" }),
      "n",
    );
    await user.type(
      screen.getByRole("textbox", { name: "library.write.body" }),
      "b",
    );
    await user.click(await button("library.save"));
    expect(save).toHaveBeenCalledWith({ name: "n", summary: "", body: "b" });
  });
});

describe("in use", () => {
  const mine = async (skill: OwnSkill, of: Partial<LibraryPort> = {}) => {
    const user = userEvent.setup();
    const port = library({ mine: async () => [skill], ...of });
    await user.click(
      await screen.findByRole("tab", { name: "library.mine 1" }),
    );
    await user.click(await button(skill.name));
    return { user, port };
  };

  test("says when none is", async () => {
    const user = userEvent.setup();
    library();
    await user.click(
      await screen.findByRole("tab", { name: "library.mine 0" }),
    );
    expect(screen.getByText("library.mine.none")).toBeVisible();
  });

  test("shows the changed lines and takes the new version", async () => {
    const takeVersion = vi.fn(async () => undefined);
    const newer = {
      version: 3,
      sha256: "s2",
      name: "replies",
      summary: "answers mail",
      body: "one\nthree",
    };
    const { user } = await mine(own({ newer }), { takeVersion });
    const changes = screen.getByRole("region", { name: "library.newer" });
    expect(changes).toHaveTextContent("skills.apply.removed two");
    expect(changes).toHaveTextContent("skills.apply.added three");
    await user.click(await button("library.newer.use"));
    expect(takeVersion).toHaveBeenCalledWith({ id: "o1", sha256: "s2" });
  });

  test("is removed after being asked once", async () => {
    const remove = vi.fn(async () => undefined);
    const { user } = await mine(own(), { remove });
    await user.click(await button("library.remove"));
    expect(remove).not.toHaveBeenCalled();
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: "library.remove",
      }),
    );
    expect(remove).toHaveBeenCalledWith("o1");
  });

  test("changes which bots use it", async () => {
    const retarget = vi.fn(async () => undefined);
    const { user } = await mine(own({ bots: ["b1"] }), { retarget });
    await user.click(await button("library.used"));
    const dialog = screen.getByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Momo" }));
    await user.click(
      within(dialog).getByRole("button", { name: "library.save" }),
    );
    expect(retarget).toHaveBeenCalledWith("o1", []);
  });
});

describe("what the list and a text say of themselves", () => {
  test("says that the list is of a format the app does not read", async () => {
    library({
      browse: async () => ({ ...read([]), publicUnreadable: true }),
    });
    expect(await screen.findByText("library.unreadable")).toBeVisible();
  });

  test("says that a commit named by the address was not checked", async () => {
    const user = userEvent.setup();
    for (const commitNamed of [false, true]) {
      library({
        preview: async () => ({
          ref: { kind: "file" },
          sha256: "s",
          name: "notes",
          summary: "",
          body: "text",
          left: 0,
          origin: { kind: "github" },
          commitNamed,
        }),
      });
      await user.click(await button("library.new"));
      await user.click(
        await screen.findByRole("menuitem", { name: "library.new.file" }),
      );
      await screen.findByRole("heading", { name: "notes" });
      expect(!!screen.queryByText("library.commitNamed")).toBe(commitNamed);
      cleanup();
    }
  });
});
