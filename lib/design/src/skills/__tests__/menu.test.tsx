import {
  act,
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, test, vi } from "vitest";

import { SeatSkills } from "../accept";
import { type SkillsEnv, SkillsProvider } from "../env";
import { SkillPageLine } from "../page-line";
import type {
  SeatSkillsPort,
  SkillDetail,
  SkillsPort,
  WaitingSkill,
} from "../port";
import { SkillsStart } from "../start";
import { SkillsWaitingRow } from "../waiting-row";

afterEach(cleanup);

class Stale extends Error {}

const env: SkillsEnv = {
  t: (word, values) => [word, ...Object.values(values ?? {})].join(" "),
  why: (error) => (error as Error).message,
  stale: (error) => error instanceof Stale,
  when: (at) => at,
};

const within_ = (node: React.ReactNode) => (
  <SkillsProvider env={env}>{node}</SkillsProvider>
);

const waiting = (of: Partial<WaitingSkill> = {}): WaitingSkill => ({
  skill: "s1",
  version: 4,
  name: "refunds",
  body: "one\nthree",
  appliedBy: "u1",
  appliedAt: "monday",
  ...of,
});

function seat(items: WaitingSkill[], of: Partial<SeatSkillsPort> = {}) {
  const port = {
    waiting: vi.fn(async () => items),
    accept: vi.fn(async () => undefined),
    members: vi.fn(async () => [{ id: "u1", name: "Sam" }]),
    ...of,
  };
  const done = vi.fn();
  render(
    within_(
      <SeatSkills port={port} org="o1" seat="b1" bot="Momo" done={done} />,
    ),
  );
  return { port, done };
}

const skill = (name: string) => screen.findByRole("region", { name });

describe("accepting", () => {
  test("a first skill shows who applied it and the whole text", async () => {
    seat([waiting()]);
    const one = await skill("refunds");
    expect(
      await within(one).findByText("skills.appliedBy Sam monday"),
    ).toBeVisible();
    expect(one).toHaveTextContent("one");
    expect(one).toHaveTextContent("three");
    expect(screen.getByText("skills.accept.about")).toBeVisible();
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual([
      "skills.accept",
    ]);
  });

  test("a changed skill shows what the bot is given beside it", async () => {
    seat([
      waiting({
        accepted: { version: 3, name: "returns", body: "one\ntwo" },
      }),
    ]);
    const one = await skill("refunds");
    expect(one).toHaveTextContent("two");
    expect(one).toHaveTextContent("three");
    expect(one).toHaveTextContent("returns");
  });

  test("by the keyboard alone, one skill at the version shown", async () => {
    const { port, done } = seat([
      waiting(),
      waiting({ skill: "s2", name: "leave", version: 1 }),
    ]);
    const second = await skill("leave");
    const user = userEvent.setup();
    await user.tab();
    await user.tab();
    expect(
      within(second).getByRole("button", { name: "skills.accept" }),
    ).toHaveFocus();
    await user.keyboard("{Enter}");
    await waitFor(() => expect(done).toHaveBeenCalled());
    expect(document.activeElement?.hasAttribute("data-waiting")).toBe(true);
    expect(port.accept).toHaveBeenCalledTimes(1);
    expect(port.accept).toHaveBeenCalledWith("o1", "b1", {
      skill: "s2",
      version: 1,
    });
    await waitFor(() => expect(port.waiting).toHaveBeenCalledTimes(2));
  });

  test("a version applied meanwhile is said and read again", async () => {
    const { port } = seat([waiting()], {
      accept: vi.fn(async () => {
        throw new Stale();
      }),
    });
    await userEvent.click(
      await screen.findByRole("button", { name: "skills.accept" }),
    );
    expect(await screen.findByText("skills.apply.moved")).toBeVisible();
    await waitFor(() => expect(port.waiting).toHaveBeenCalledTimes(2));
  });

  test("a read that fails is said", async () => {
    seat([], {
      waiting: vi.fn(async () => {
        throw new Error("down");
      }),
    });
    expect(await screen.findByText("skills.failed down")).toBeVisible();
    expect(screen.queryByText(/skills\.inbox/)).toBeNull();
  });

  test("says no number while it reads", async () => {
    seat([], { waiting: () => new Promise<never>(() => {}) });
    await screen.findByText("skills.reading");
    expect(screen.queryByText(/skills\.inbox/)).toBeNull();
  });

  test("what acceptance means is said once for them all", async () => {
    seat([waiting(), waiting({ skill: "s2", name: "leave" })]);
    await skill("leave");
    expect(screen.getAllByText("skills.accept.about")).toHaveLength(1);
  });

  test("every button is locked while one is accepted", async () => {
    const accept = vi.fn(() => new Promise<never>(() => {}));
    seat([waiting(), waiting({ skill: "s2", name: "leave" })], { accept });
    await skill("leave");
    const buttons = screen.getAllByRole("button", { name: "skills.accept" });
    await userEvent.click(buttons[0]);
    for (const button of buttons) expect(button).toBeDisabled();
    await userEvent.click(buttons[1]);
    expect(accept).toHaveBeenCalledTimes(1);
  });

  test("a refusal gives its reason", async () => {
    seat([waiting()], {
      accept: vi.fn(async () => {
        throw new Error("off");
      }),
    });
    await userEvent.click(
      await screen.findByRole("button", { name: "skills.accept" }),
    );
    expect(await screen.findByText("skills.failed off")).toBeVisible();
  });

  test("what could not be read is read again", async () => {
    const read = vi
      .fn()
      .mockRejectedValueOnce(new Error("down"))
      .mockResolvedValue([waiting()]);
    seat([], { waiting: read });
    await userEvent.click(
      await screen.findByRole("button", { name: "skills.retry" }),
    );
    await skill("refunds");
  });
});

describe("the Inbox's row", () => {
  const row = (count: number) =>
    render(within_(<SkillsWaitingRow bot="Momo" count={count} more="more" />));

  test("says the bot and how many", () => {
    row(2);
    expect(screen.getByText("skills.inbox 2")).toBeVisible();
    expect(screen.getByText("Momo")).toBeVisible();
  });

  test("is not there while nothing waits", () => {
    expect(row(0).container).toBeEmptyDOMElement();
  });
});

function skills(
  changed: boolean,
  mayApply = true,
  of: Partial<SkillDetail> = {},
) {
  return {
    skill: vi.fn(async () => ({
      id: "s1",
      name: "refunds",
      summary: "",
      page: "here" as const,
      on: true,
      target: { all: true },
      version: 4,
      changed,
      versions: mayApply
        ? [{ version: 4, appliedBy: "u1", appliedAt: "monday" }]
        : undefined,
      draft: mayApply
        ? { name: "refunds", summary: "", body: "a", pageVersion: 9, left: 0 }
        : undefined,
      ...of,
    })),
    version: vi.fn(async () => ({ name: "refunds", summary: "", body: "b" })),
    apply: vi.fn(async () => undefined),
    create: vi.fn(async () => ({ id: "new" })),
  } as unknown as SkillsPort;
}

const line = (port: SkillsPort, pageVersion = 9) =>
  within_(
    <SkillPageLine port={port} org="o1" id="s1" pageVersion={pageVersion} />,
  );

describe("above a skill's page", () => {
  test("says nothing while the page is what the bots use", async () => {
    const port = skills(false);
    const { container } = render(line(port));
    await waitFor(() => expect(port.skill).toHaveBeenCalled());
    expect(container).toBeEmptyDOMElement();
  });

  test("says the version in use once the page differs", async () => {
    render(line(skills(true)));
    expect(await screen.findByText("skills.inUse 4")).toBeVisible();
    expect(screen.getByRole("button", { name: "skills.toBots" })).toBeVisible();
  });

  test("offers no application to who may not apply", async () => {
    render(line(skills(true, false)));
    expect(await screen.findByText("skills.inUse 4")).toBeVisible();
    expect(screen.queryByRole("button")).toBeNull();
  });

  test("says no version of a skill switched off", async () => {
    render(line(skills(true, true, { on: false })));
    expect(await screen.findByText("skills.changedTitle")).toBeVisible();
    expect(screen.queryByText(/skills\.inUse/)).toBeNull();
  });

  test("says nothing of a skill never applied", async () => {
    const port = skills(true, true, { version: undefined, versions: [] });
    const { container } = render(line(port));
    await waitFor(() => expect(port.skill).toHaveBeenCalled());
    await act(async () => {});
    expect(container).toBeEmptyDOMElement();
  });

  test("says a failed read, and reads again", async () => {
    const port = skills(true);
    vi.mocked(port.skill).mockRejectedValueOnce(new Error("down"));
    render(line(port));
    expect(await screen.findByText("skills.failed down")).toBeVisible();
    await userEvent.click(screen.getByRole("button", { name: "skills.retry" }));
    expect(await screen.findByText("skills.inUse 4")).toBeVisible();
  });

  const applyIt = async () => {
    await userEvent.click(
      await screen.findByRole("button", { name: "skills.toBots" }),
    );
    const action = screen.getByRole("button", {
      name: "skills.apply.action 5",
    });
    await waitFor(() => expect(action).toBeEnabled());
    await userEvent.click(action);
  };

  test("reads again once applied", async () => {
    const port = skills(true);
    render(line(port));
    await applyIt();
    expect(port.apply).toHaveBeenCalled();
    await waitFor(() => expect(port.skill).toHaveBeenCalledTimes(2));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  test("keeps a refused window, though the line went", async () => {
    const port = skills(true);
    const read = await port.skill("o1", "s1");
    vi.mocked(port.skill)
      .mockClear()
      .mockResolvedValueOnce(read)
      .mockResolvedValue({ ...read, changed: false });
    vi.mocked(port.apply).mockRejectedValue(new Stale());
    const { rerender } = render(line(port));
    await applyIt();
    await waitFor(() => expect(port.skill).toHaveBeenCalledTimes(2));
    await act(async () => {});
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByText("skills.apply.moved")).toBeVisible();
    await userEvent.click(
      within(dialog).getByRole("button", { name: "skills.cancel" }),
    );
    vi.mocked(port.skill).mockResolvedValue(read);
    rerender(line(port, 10));
    await screen.findByRole("button", { name: "skills.toBots" });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  test("another skill starts with no window", async () => {
    const port = skills(true);
    const { rerender } = render(line(port));
    await userEvent.click(
      await screen.findByRole("button", { name: "skills.toBots" }),
    );
    rerender(
      within_(<SkillPageLine port={port} org="o1" id="s2" pageVersion={9} />),
    );
    await screen.findByRole("button", { name: "skills.toBots" });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  test("reads again when the page is written", async () => {
    const port = skills(false);
    const { rerender } = render(line(port));
    await waitFor(() => expect(port.skill).toHaveBeenCalledTimes(1));
    rerender(line(port, 10));
    await waitFor(() => expect(port.skill).toHaveBeenCalledTimes(2));
  });
});

test("with no skill yet, one button makes the first", async () => {
  const port = skills(false);
  const openPage = vi.fn();
  render(within_(<SkillsStart port={port} org="o1" openPage={openPage} />));
  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: "skills.new" }));
  await user.type(screen.getByRole("textbox"), "refunds");
  await user.click(screen.getByRole("button", { name: "skills.create" }));
  await waitFor(() => expect(openPage).toHaveBeenCalledWith("new"));
  expect(port.create).toHaveBeenCalledWith("o1", "refunds");
});
