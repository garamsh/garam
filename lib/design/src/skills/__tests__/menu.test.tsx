import {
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
import type { SeatSkillsPort, SkillsPort, WaitingSkill } from "../port";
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
    expect(within(one).getByText("skills.accept.about")).toBeVisible();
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

function skills(changed: boolean, mayApply = true) {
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
    })),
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
