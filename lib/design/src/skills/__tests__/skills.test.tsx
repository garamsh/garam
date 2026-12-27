import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, test, vi } from "vitest";

import { forgetHeld, HeldFor } from "../../hooks/use-held";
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

function show(of: SkillsPort, open?: string, browse?: () => void) {
  const to = { show: vi.fn(), openPage: vi.fn() };
  render(
    <SkillsProvider env={env}>
      <SkillsSettings port={of} org="o1" open={open} browse={browse} {...to} />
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
    await screen.findByText("skills.none.title");
    await press("skills.new");
    await userEvent.type(screen.getByRole("textbox"), " refunds ");
    await press("skills.create");
    expect(of.create).toHaveBeenCalledWith("o1", "refunds");
    await waitFor(() => expect(to.openPage).toHaveBeenCalledWith("new"));
  });

  test("offers browsing beside making where there is none", async () => {
    const browse = vi.fn();
    show(port([]), undefined, browse);
    await press("library.browse");
    expect(browse).toHaveBeenCalled();
    // One button makes a skill: the head's gives way to the box's.
    expect(screen.getAllByRole("button", { name: "skills.new" })).toHaveLength(
      1,
    );
    expect(screen.getByText("skills.none.how")).toBeTruthy();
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
    expect(screen.queryByText("skills.none.title")).toBeNull();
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

  test("takes a team away, but never the only one", async () => {
    const of = one({ target: { teams: ["t1", "t2"] } });
    show(of, "s1");
    await press("skills.who.remove Sales");
    expect(of.change).toHaveBeenCalledWith("o1", "s1", {
      seen: 4,
      target: { teams: ["t2"] },
    });
    cleanup();
    show(one({ target: { teams: ["t1"] } }), "s1");
    await screen.findByText("Sales");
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

const never = () => new Promise<never>(() => {});
const fails = (reason: string) => async () => {
  throw new Error(reason);
};

describe("teams that are not read", () => {
  test.each([
    ["while they are read", never],
    ["where they cannot be read", fails("offline")],
  ])("none is called deleted or removable %s", async (_, teams) => {
    show(one({ target: { teams: ["t1", "t2"] } }, { teams }), "s1");
    await screen.findByRole("region", { name: "skills.who" });
    expect(screen.queryByText("skills.unknownTeam")).toBeNull();
    expect(
      screen.queryByRole("button", { name: /skills\.who\.remove/ }),
    ).toBeNull();
    gone("skills.who.change");
  });

  test("says that they could not be read", async () => {
    show(one({ target: { teams: ["t1"] } }, { teams: fails("off") }), "s1");
    await screen.findByText("skills.teams.unread");
  });

  test("the list calls none deleted while they are read", async () => {
    show(port([skill({ target: { teams: ["t1"] } })], { teams: never }));
    await button("refunds");
    expect(screen.queryByText("skills.unknownTeam")).toBeNull();
  });

  test("a team read and not found is called deleted", async () => {
    show(one({ target: { teams: ["gone", "t1"] } }), "s1");
    await button("skills.who.remove skills.unknownTeam");
  });

  test("an organization without teams says so", async () => {
    show(
      one(
        { version: undefined, target: undefined, versions: [], on: false },
        { teams: async () => [] },
      ),
      "s1",
    );
    await press("skills.review");
    await userEvent.click(screen.getByLabelText("skills.who.teams"));
    expect(screen.getByText("skills.teams.none")).toBeTruthy();
  });
});

describe("what may not be done", () => {
  test("nothing is applied before the version in use is read", async () => {
    show(one({ changed: true }, { version: never }), "s1");
    await press("skills.review");
    expect(
      (await button("skills.apply.action 5")).hasAttribute("disabled"),
    ).toBe(true);
    expect(screen.getByText("skills.apply.reading")).toBeTruthy();
  });

  test("a version that could not be read is read again", async () => {
    const version = vi.fn().mockRejectedValue(new Error("off"));
    show(one({ changed: true }, { version }), "s1");
    await press("skills.review");
    await press("skills.retry");
    await waitFor(() => expect(version).toHaveBeenCalledTimes(2));
  });

  test("who may not apply has nothing to change", async () => {
    show(one({ versions: undefined, changed: true }), "s1");
    await button("skills.open");
    gone("skills.who.change");
    gone("skills.review");
    expect(
      screen.queryByRole("button", { name: /skills\.who\.remove/ }),
    ).toBeNull();
    expect(screen.queryByRole("switch")).toBeNull();
  });

  test("who may not apply removes no team", async () => {
    show(one({ versions: undefined, target: { teams: ["t1", "t2"] } }), "s1");
    await screen.findByText("Sales");
    gone("skills.who.remove Sales");
  });

  test("no team past twenty", async () => {
    const teams = Array.from({ length: 21 }, (_, at) => ({
      id: `t${at}`,
      name: `team ${at}`,
    }));
    show(
      one(
        { target: { teams: teams.slice(0, 20).map((team) => team.id) } },
        { teams: async () => teams },
      ),
      "s1",
    );
    await press("skills.who.change");
    const dialog = screen.getByRole("dialog");
    expect(
      within(dialog).getByRole("checkbox", { name: "team 20" }),
    ).toBeDisabled();
    expect(
      within(dialog).getByRole("checkbox", { name: "team 0" }),
    ).toBeEnabled();
  });
});

describe("the teams the caller may not read", () => {
  test("stay through every choice", async () => {
    show(one({ target: { teams: ["t1"], others: true } }), "s1");
    await press("skills.who.change");
    await userEvent.click(screen.getByRole("checkbox", { name: "Sales" }));
    expect(await button("skills.save")).toBeEnabled();
    await userEvent.click(screen.getByLabelText("skills.who.allBots"));
    await userEvent.click(screen.getByLabelText("skills.who.teams"));
    expect(await button("skills.save")).toBeEnabled();
  });
});

describe("a step", () => {
  test("is read again and shown once taken", async () => {
    const of = one({ target: { teams: ["t1", "t2"] } });
    show(of, "s1");
    await press("skills.who.remove Sales");
    await waitFor(() => expect(of.skill).toHaveBeenCalledTimes(2));
  });

  test("refused is said", async () => {
    show(
      one({ target: { teams: ["t1", "t2"] } }, { change: fails("too many") }),
      "s1",
    );
    await press("skills.who.remove Sales");
    await screen.findByText("skills.failed too many");
  });

  test("leaves the focus on its section", async () => {
    show(one({ target: { teams: ["t1", "t2"] } }, { change: never }), "s1");
    await press("skills.who.remove Sales");
    expect(screen.getByRole("region", { name: "skills.who" })).toHaveFocus();
  });

  test("is taken once however often it is pressed", async () => {
    const apply = vi.fn(never);
    show(one({ changed: true }, { apply }), "s1");
    await press("skills.review");
    const press5 = await button("skills.apply.action 5");
    await waitFor(() => expect(press5).toBeEnabled());
    await userEvent.click(press5);
    expect(press5).toBeDisabled();
    fireEvent.submit(press5.closest("form")!);
    expect(apply).toHaveBeenCalledTimes(1);
  });

  test("the switch is pressed once", async () => {
    const change = vi.fn(never);
    show(port([skill()], { change }));
    const flip = await screen.findByRole("switch");
    await userEvent.click(flip);
    await userEvent.click(flip);
    expect(change).toHaveBeenCalledTimes(1);
  });

  test("who gets it is saved on the version read anew", async () => {
    const change = vi
      .fn()
      .mockRejectedValueOnce(new Stale())
      .mockResolvedValue(0);
    const read = vi
      .fn()
      .mockResolvedValueOnce(skill({ target: { teams: ["t1"] } }))
      .mockResolvedValue(skill({ version: 5, target: { teams: ["t2"] } }));
    show(port([], { skill: read, change }), "s1");
    await press("skills.who.change");
    await press("skills.save");
    await screen.findByText("skills.apply.moved");
    const dialog = screen.getByRole("dialog");
    await waitFor(() =>
      expect(
        within(dialog).getByRole("checkbox", { name: "Support" }),
      ).toBeChecked(),
    );
    await press("skills.save");
    expect(change).toHaveBeenLastCalledWith("o1", "s1", {
      seen: 5,
      target: { teams: ["t2"] },
    });
  });

  test("done after its window was left moves nowhere", async () => {
    let done = () => {};
    const create = vi.fn(
      () =>
        new Promise<{ id: string }>((resolve) => {
          done = () => resolve({ id: "new" });
        }),
    );
    const of = port([], { create });
    const to = show(of);
    await press("skills.new");
    await userEvent.type(screen.getByRole("textbox"), "x");
    await press("skills.create");
    await press("skills.cancel");
    await act(async () => done());
    expect(to.openPage).not.toHaveBeenCalled();
    await waitFor(() => expect(of.skills).toHaveBeenCalledTimes(2));
  });
});

test("a version that cannot be read is named so, and is replaced and switched off", async () => {
  const unread = { name: "", summary: "", changed: true };
  const of = port([skill(unread)], {
    skill: vi.fn(async () => skill(unread)),
    version: vi.fn(async () => {
      throw new Error("lost");
    }),
  });
  show(of);
  await userEvent.click(
    await screen.findByRole("switch", {
      name: "skills.switch skills.unreadable",
    }),
  );
  expect(of.change).toHaveBeenCalledWith("o1", "s1", { on: false });
  cleanup();
  show(of, "s1");
  await screen.findByRole("heading", { name: "skills.unreadable" });
  await press("skills.review");
  await screen.findByText("skills.apply.unread");
  await press("skills.apply.action 5");
  expect(of.apply).toHaveBeenCalledWith("o1", "s1", {
    pageVersion: 9,
    seen: 4,
    target: undefined,
  });
});

test("what was read stays where reading again fails", async () => {
  const skills = vi
    .fn()
    .mockResolvedValueOnce({ mayApply: true, items: [skill()] })
    .mockRejectedValue(new Error("offline"));
  show(port([], { skills }));
  await userEvent.click(await screen.findByRole("switch"));
  await screen.findByText("skills.failed offline");
  await button("refunds");
});

describe("what is drawn only for some skills", () => {
  test("no box where the page is as applied", async () => {
    show(one({ changed: false }), "s1");
    await button("skills.open");
    gone("skills.review");
    expect(screen.queryByText("skills.changedTitle")).toBeNull();
  });

  test("no version in use said of a skill switched off", async () => {
    show(one({ changed: true, on: false, changedAt: "today" }), "s1");
    await screen.findByText("skills.changedAt today");
    expect(screen.queryByText(/skills\.inUse/)).toBeNull();
  });

  test("no switch before it is applied", async () => {
    show(one({ version: undefined, target: undefined, on: false }), "s1");
    await button("skills.review");
    expect(screen.queryByRole("switch")).toBeNull();
  });

  test("the list says that the teams could not be read", async () => {
    show(port([skill({ target: { teams: ["t1"] } })], { teams: fails("off") }));
    const list = await screen.findByRole("list", { name: "skills.title" });
    await within(list).findAllByText("skills.teams.unread");
    await screen.findByText("skills.failed off");
  });
});

describe("after a step", () => {
  test("who gets it is read again", async () => {
    const of = one({ target: { teams: ["t1"] } });
    show(of, "s1");
    await press("skills.who.change");
    await userEvent.click(screen.getByLabelText("Support"));
    await press("skills.save");
    await waitFor(() => expect(of.skill).toHaveBeenCalledTimes(2));
  });

  test("an application is read again", async () => {
    const of = one({ changed: true });
    show(of, "s1");
    await press("skills.review");
    const apply = await button("skills.apply.action 5");
    await waitFor(() => expect(apply).toBeEnabled());
    await userEvent.click(apply);
    await waitFor(() => expect(of.skill).toHaveBeenCalledTimes(2));
  });

  test("an older version taken leaves the focus on the versions", async () => {
    const of = one(
      {
        versions: [
          { version: 3, appliedBy: "u1", appliedAt: "sunday" },
          { version: 4, appliedBy: "u1", appliedAt: "monday" },
        ],
      },
      { change: never },
    );
    show(of, "s1");
    await press("skills.use v3");
    expect(
      screen.getByRole("region", { name: "skills.versions" }),
    ).toHaveFocus();
  });
});

describe("the skills come back to", () => {
  const open = (of: SkillsPort) =>
    render(
      <HeldFor account="sam">
        <SkillsProvider env={env}>
          <SkillsSettings
            port={of}
            org="o1"
            show={vi.fn()}
            openPage={vi.fn()}
          />
        </SkillsProvider>
      </HeldFor>,
    );
  const silent = () => port([], { skills: () => new Promise(() => {}) });
  afterEach(forgetHeld);

  test("are drawn as they were read before the port answers", async () => {
    const first = open(port([skill()]));
    await screen.findByText("refunds");
    first.unmount();

    open(silent());

    expect(screen.getByText("refunds")).toBeTruthy();
  });

  test("are not held once a read of them fails", async () => {
    const first = open(port([skill()]));
    await screen.findByText("refunds");
    first.unmount();
    const second = open(
      port([], {
        skills: async () => {
          throw new Error("forbidden");
        },
      }),
    );
    await screen.findByText(/forbidden/);
    second.unmount();

    open(silent());

    expect(screen.queryByText("refunds")).toBeNull();
  });
});
