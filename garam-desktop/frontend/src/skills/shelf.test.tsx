import { forgetHeld } from "@garam/design/hooks/use-held";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { Kind } from "../core/hub";
import type { SkillCalls } from "../core/skillAdmin";
import type { LibraryCalls } from "../core/skillLibrary";
import { Skills } from "./Skills";

beforeEach(() => {
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  );
});

afterEach(() => {
  cleanup();
  forgetHeld();
});

const own = (name: string, over: Record<string, unknown> = {}) => ({
  id: name,
  name,
  summary: `what ${name} does`,
  kind: "own",
  source: {},
  allBots: false,
  bots: [] as string[],
  ...over,
});

const listed = {
  public: {
    id: "post",
    version: 1,
    seen: "s",
    name: { ko: "홍보 글", en: "Posts" },
    summary: { ko: "홍보", en: "posting" },
    body: "b",
    left: 0,
    source: { author: "a", repository: "r", path: "p", commit: "c" },
    license: { spdx: "MIT", text: "t" },
    added: false,
  },
};

const OPS = "grn:acme/iam/group/ops";

function library() {
  return {
    skills: vi.fn(async () => [
      own("everyone", { allBots: true }),
      own("some", { bots: ["ada"] }),
      own("unused"),
    ]),
    orgReferences: vi.fn(async () => []),
    organizations: vi.fn(async () => [
      { id: "acme", name: "Acme" },
      { id: "broken", name: "Broken" },
    ]),
    teams: vi.fn(async () => [{ grn: OPS, name: "Ops" }]),
    participants: vi.fn(async () => [
      { id: "ada", name: "Ada", kind: Kind.KindBot, look: "", role: "" },
    ]),
    ownBots: vi.fn(async (ids: string[]) => ids),
    takesPublic: vi.fn(async () => false),
    public: vi.fn(async () => ({
      items: [listed.public],
      readAt: new Date().toISOString(),
      state: "",
    })),
  };
}

const skills = {
  teams: vi.fn(async () => [{ grn: OPS, name: "Ops" }]),
  list: vi.fn(async (_account: string, org: string) => {
    if (org === "broken") throw new Error("down");
    const one = (id: string, over: object) => ({
      id,
      name: id,
      summary: "",
      page: "here",
      on: true,
      version: 1,
      ...over,
    });
    return {
      mayApply: false,
      items: [
        one("whole", { target: { all: true } }),
        one("hidden-team", { target: { teams: [], others: true } }),
        one("of-ops", { target: { teams: [OPS] } }),
        one("draft", { version: undefined }),
        one("stopped", { on: false, target: { all: true } }),
      ],
    };
  }),
};

function show() {
  const calls = library();
  render(
    <Skills
      head={(action) => <header>{action}</header>}
      library={calls as unknown as LibraryCalls}
      skills={skills as unknown as SkillCalls}
      account="sam"
    />,
  );
}

const row = async (name: string) =>
  (await screen.findByRole("button", { name })).closest("li")!;

test("each skill says where it is given", async () => {
  show();

  expect((await row("everyone")).textContent).toContain(
    "All my bots on this PC",
  );
  expect((await row("some")).textContent).toContain("Ada");
  expect((await row("unused")).textContent).toContain(
    "Not given to anyone yet",
  );
  expect((await row("whole")).textContent).toContain("All of Acme");
  expect((await row("of-ops")).textContent).toContain("Ops");
  expect((await row("hidden-team")).textContent).toContain("Other teams");
  expect((await row("draft")).textContent).toContain("Not given to anyone yet");
  expect((await row("stopped")).textContent).toContain("Off");
});

// One organization that does not answer leaves the others listed.
test("lists the organizations that answer", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  show();

  expect(
    await screen.findByRole("region", { name: "Acme skills" }),
  ).toBeTruthy();
  expect(screen.queryByRole("region", { name: "Broken skills" })).toBeNull();
});

test("a public skill is searched for and given from its row", async () => {
  show();
  await screen.findByRole("button", { name: "Posts" });

  fireEvent.change(screen.getByRole("textbox"), {
    target: { value: "nothing like it" },
  });
  expect(screen.queryByRole("button", { name: "Posts" })).toBeNull();
  fireEvent.change(screen.getByRole("textbox"), { target: { value: "" } });
  fireEvent.click(screen.getByRole("button", { name: "Give" }));

  expect(await screen.findByRole("dialog")).toBeTruthy();
});
