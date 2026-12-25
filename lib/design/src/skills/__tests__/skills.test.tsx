import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, test, vi } from "vitest";

import { type SkillsEnv, SkillsProvider } from "../env";
import type { Skill, SkillDetail, SkillsPort } from "../port";
import { SkillsSettings } from "../screen";

afterEach(cleanup);

class Stale extends Error {}

const env: SkillsEnv = {
  t: (word, values) => [word, ...Object.values(values ?? {})].join(" "),
  why: (error) => (error as Error).message,
  stale: (error) => error instanceof Stale,
  when: (at) => at,
};

const skill = (of: Partial<SkillDetail> = {}): SkillDetail => ({
  id: "s1",
  name: "refunds",
  summary: "how to refund",
  page: "here",
  on: true,
  target: { all: true },
  version: 4,
  changed: false,
  versions: [{ version: 4, appliedBy: "u1", appliedAt: "monday" }],
  draft: {
    name: "refunds",
    summary: "how to refund",
    body: "one\nthree",
    pageVersion: 9,
    left: 0,
  },
  ...of,
});

function port(
  items: Skill[],
  { mayApply = true, ...of }: Partial<SkillsPort> & { mayApply?: boolean } = {},
) {
  const fake = {
    skills: vi.fn(async () => ({ mayApply, items })),
    skill: vi.fn(async () => skill()),
    version: vi.fn(async () => ({
      name: "refunds",
      summary: "how to refund",
      body: "one\ntwo",
    })),
    create: vi.fn(async () => ({ id: "new" })),
    apply: vi.fn(async () => undefined),
    change: vi.fn(async () => undefined),
    remove: vi.fn(async () => undefined),
    teams: vi.fn(async () => [
      { id: "t1", name: "Sales" },
      { id: "t2", name: "Support" },
    ]),
    members: vi.fn(async () => [{ id: "u1", name: "Sam" }]),
    ...of,
  };
  return fake satisfies SkillsPort;
}

function show(of: SkillsPort, open?: string) {
  const to = { show: vi.fn(), openPage: vi.fn() };
  render(
    <SkillsProvider env={env}>
      <SkillsSettings port={of} org="o1" open={open} {...to} />
    </SkillsProvider>,
  );
  return to;
}

const one = (of: Partial<SkillDetail>, more: Partial<SkillsPort> = {}) =>
  port([], { skill: vi.fn(async () => skill(of)), ...more });

const button = (name: string) => screen.findByRole("button", { name });
const press = async (name: string) => userEvent.click(await button(name));
const gone = (name: string) =>
  expect(screen.queryByRole("button", { name })).toBeNull();

describe("the list", () => {
  test("says that there is none, and makes one and opens its page", async () => {
    const of = port([]);
    const to = show(of);
    await screen.findByText("skills.none");
    await press("skills.new");
    await userEvent.type(screen.getByRole("textbox"), " refunds ");
    await press("skills.create");
    expect(of.create).toHaveBeenCalledWith("o1", "refunds");
    await waitFor(() => expect(to.openPage).toHaveBeenCalledWith("new"));
  });

  test("says who gets each, and switches only applied ones", async () => {
    const of = port([
      skill({ changed: true, target: { teams: ["t1"], others: true } }),
      skill({
        id: "s2",
        name: "draft",
        version: undefined,
        target: undefined,
        on: false,
      }),
    ]);
    const to = show(of);
    const list = await screen.findByRole("list", { name: "skills.title" });
    await within(list).findAllByText("Sales, skills.otherTeams");
    expect(within(list).getAllByText("skills.unused").length).toBeGreaterThan(
      0,
    );
    expect(within(list).getByText("skills.changed")).toBeTruthy();
    expect(screen.getAllByRole("switch")).toHaveLength(1);
    await userEvent.click(screen.getByRole("switch"));
    expect(of.change).toHaveBeenCalledWith("o1", "s1", { on: false });
    await press("draft");
    expect(to.show).toHaveBeenCalledWith("s2");
  });

  test("names the version seen when switching on, and says a refusal", async () => {
    const of = port([skill({ on: false })], {
      change: vi.fn(async () => {
        throw new Error("too many");
      }),
    });
    show(of);
    await userEvent.click(await screen.findByRole("switch"));
    expect(of.change).toHaveBeenCalledWith("o1", "s1", { on: true, seen: 4 });
    await screen.findByText("skills.failed too many");
  });

  test("offers who may not apply nothing to change", async () => {
    show(port([skill()], { mayApply: false }));
    await button("refunds");
    gone("skills.new");
    expect(screen.queryByRole("switch")).toBeNull();
  });

  test("says that it could not be read", async () => {
    show(
      port([], {
        skills: vi.fn(async () => {
          throw new Error("offline");
        }),
      }),
    );
    await screen.findByText("skills.failed offline");
    expect(screen.queryByText("skills.none")).toBeNull();
    await button("skills.retry");
  });
});

describe("one skill", () => {
  test("applies the first time only to those chosen", async () => {
    const of = one({
      version: undefined,
      target: undefined,
      versions: [],
      on: false,
    });
    show(of, "s1");
    await press("skills.review");
    expect(screen.queryByRole("switch")).toBeNull();
    expect(
      (await button("skills.apply.action 1")).hasAttribute("disabled"),
    ).toBe(true);
    await userEvent.click(screen.getByLabelText("skills.who.teams"));
    await userEvent.click(screen.getByLabelText("Support"));
    await press("skills.apply.action 1");
    expect(of.apply).toHaveBeenCalledWith("o1", "s1", {
      pageVersion: 9,
      seen: 0,
      target: { teams: ["t2"] },
    });
    expect(of.version).not.toHaveBeenCalled();
  });

  test("shows what a change takes out and puts in, by keyboard", async () => {
    const of = one({ changed: true, changedBy: "u1", changedAt: "today" });
    show(of, "s1");
    await screen.findByText("skills.changedBy Sam today skills.inUse 4");
    (await button("skills.review")).focus();
    await userEvent.keyboard("{Enter}");
    const body = await screen.findByRole("region", {
      name: "skills.apply.body",
    });
    expect(body.querySelector('[data-mark="-"]')?.textContent).toContain("two");
    expect(body.querySelector('[data-mark="+"]')?.textContent).toContain(
      "three",
    );
    expect(screen.queryByText(/skills\.apply\.left/)).toBeNull();
    (await button("skills.apply.action 5")).focus();
    await userEvent.keyboard("{Enter}");
    expect(of.apply).toHaveBeenCalledWith("o1", "s1", {
      pageVersion: 9,
      seen: 4,
      target: undefined,
    });
  });

  test("draws the text as letters and says what is left out", async () => {
    show(
      one({
        changed: true,
        draft: {
          name: "refunds",
          summary: "how to refund",
          body: "<b>bold</b> **stars**",
          pageVersion: 9,
          left: 2,
        },
      }),
      "s1",
    );
    await press("skills.review");
    await screen.findByText("<b>bold</b> **stars**");
    expect(screen.getByText("skills.apply.left 2")).toBeTruthy();
  });

  test.each([
    ["the page", { pageVersion: 10, version: 4 }],
    ["the version in use", { pageVersion: 9, version: 5 }],
  ])("shows the new text when %s moved", async (_, moved) => {
    const read = skill({ changed: true });
    const next = skill({
      changed: true,
      version: moved.version,
      versions: [
        { version: moved.version, appliedBy: "u1", appliedAt: "today" },
      ],
      draft: { ...read.draft!, body: "newer", pageVersion: moved.pageVersion },
    });
    const apply = vi
      .fn()
      .mockRejectedValueOnce(new Stale())
      .mockResolvedValue(0);
    const of = port([], {
      skill: vi.fn().mockResolvedValueOnce(read).mockResolvedValue(next),
      apply,
    });
    show(of, "s1");
    await press("skills.review");
    await press("skills.apply.action 5");
    await screen.findByText("skills.apply.moved");
    await screen.findByText("newer");
    await press(`skills.apply.action ${moved.version + 1}`);
    expect(apply).toHaveBeenLastCalledWith("o1", "s1", {
      pageVersion: moved.pageVersion,
      seen: moved.version,
      target: undefined,
    });
  });

  test("changes who gets it, leaving the teams it cannot read", async () => {
    const of = one({ target: { teams: ["t1"], others: true } });
    show(of, "s1");
    await press("skills.who.remove Sales");
    expect(of.change).toHaveBeenCalledWith("o1", "s1", {
      seen: 4,
      target: { teams: [] },
    });
    await press("skills.who.change");
    await userEvent.click(screen.getByLabelText("Support"));
    await press("skills.save");
    expect(of.change).toHaveBeenLastCalledWith("o1", "s1", {
      seen: 4,
      target: { teams: ["t1", "t2"] },
    });
  });

  test("keeps the last team", async () => {
    show(one({ target: { teams: ["t1"] } }), "s1");
    await button("skills.who.change");
    gone("skills.who.remove Sales");
  });

  test("goes back to an older version", async () => {
    const of = one({
      versions: [
        { version: 3, appliedBy: "left", appliedAt: "sunday" },
        { version: 4, appliedBy: "u1", appliedAt: "monday" },
      ],
    });
    show(of, "s1");
    await screen.findByText("skills.applied sunday");
    await screen.findByText("skills.appliedBy Sam monday");
    await press("skills.use v3");
    expect(of.change).toHaveBeenCalledWith("o1", "s1", {
      seen: 4,
      version: 3,
    });
  });

  test("says that the page is in the trash, and offers no deletion", async () => {
    show(one({ page: "trash", draft: undefined }), "s1");
    await screen.findByText("skills.page.trash");
    gone("skills.delete");
    gone("skills.open");
  });

  test("deletes a skill whose page is gone, after asking once", async () => {
    const of = one({ page: "gone", draft: undefined });
    const to = show(of, "s1");
    await press("skills.delete");
    expect(of.remove).not.toHaveBeenCalled();
    const dialog = screen.getByRole("dialog");
    await userEvent.click(
      within(dialog).getByRole("button", { name: "skills.delete" }),
    );
    expect(of.remove).toHaveBeenCalledWith("o1", "s1");
    await waitFor(() => expect(to.show).toHaveBeenCalledWith());
  });

  test("leaves the rest to who may not read the page", async () => {
    show(one({ draft: undefined, changed: true }), "s1");
    await button("skills.who.change");
    expect(screen.getByRole("switch")).toBeTruthy();
    gone("skills.open");
    gone("skills.review");
  });

  test("opens the page", async () => {
    const to = show(one({}), "s1");
    await press("skills.open");
    expect(to.openPage).toHaveBeenCalledWith("s1");
  });
});
