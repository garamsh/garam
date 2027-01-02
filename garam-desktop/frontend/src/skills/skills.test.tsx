import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { useMemo } from "react";
import { forgetHeld } from "@garam/design/hooks/use-held";
import { SkillsProvider } from "@garam/design/skills/env";
import { SkillPage } from "@garam/design/skills/skill";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { Paused } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/registeredbot";
import { Cowork } from "../cowork/Cowork";
import { NodeType } from "../core/coworkCore";
import { coworkPort } from "../cowork/coworkPort";
import { InboxSeat } from "../inbox/InboxSeat";
import { WaitingAnswer } from "../inbox/WaitingAnswer";
import type { SeatView } from "../core/registeredBots";
import type { SkillCalls } from "../core/skillAdmin";
import {
  seatSkillsPort,
  skillsPort,
  useSkills,
  useSkillsEnv,
} from "./skillsPort";
import { coworkNode, fakeCowork } from "../testing/stubCowork";
import { stubCore } from "../testing/stubCore";

beforeEach(() => {
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  );
  Element.prototype.scrollIntoView = vi.fn();
});

afterEach(() => {
  cleanup();
  forgetHeld();
  localStorage.clear();
  vi.useRealTimers();
});

const SAM = "grn:user:sam";

const review = {
  id: "n-Skills/Review",
  name: "Review",
  summary: "How we review.",
  page: "here",
  on: true,
  version: 2,
  target: { all: true },
  changed: true,
};

// The skills of an organization the account may apply them in.
function calls(over: Partial<SkillCalls> = {}): SkillCalls {
  return {
    list: vi.fn(async () => ({ mayApply: true, items: [review] })),
    skill: vi.fn(async () => ({
      ...review,
      draft: {
        name: "Review",
        summary: "",
        body: "Read it twice.",
        pageVersion: 3,
        left: 0,
      },
      versions: [{ version: 2, appliedBy: SAM, appliedAt: "2026-12-20" }],
    })),
    version: vi.fn(async () => ({ name: "Review", summary: "", body: "" })),
    create: vi.fn(async () => "n-new"),
    apply: vi.fn(async () => {}),
    change: vi.fn(async () => {}),
    remove: vi.fn(async () => {}),
    waiting: vi.fn(async () => []),
    accept: vi.fn(async () => {}),
    members: vi.fn(async () => []),
    teams: vi.fn(async () => []),
    ...over,
  } as SkillCalls;
}

const unsupported = async () => {
  throw Object.assign(new Error("the server does not have this yet"), {
    cause: { code: "server.unsupported" },
  });
};

test("each step of the screens is one call of the core, as the account", async () => {
  const core = calls();
  const port = skillsPort(core, SAM);
  const seats = seatSkillsPort(core, SAM);

  await port.skills("o1");
  await port.skill("o1", "k1");
  await port.version("o1", "k1", 1);
  await port.create("o1", "Review");
  await port.apply("o1", "k1", { pageVersion: 3, seen: 2 });
  await port.change("o1", "k1", { on: false });
  await port.remove("o1", "k1");
  await port.teams("o1");
  await port.members("o1");
  await seats.waiting("o1", "s1");
  await seats.accept("o1", "s1", { skill: "k1", version: 2 });

  expect(core.list).toHaveBeenCalledWith(SAM, "o1");
  expect(core.skill).toHaveBeenCalledWith(SAM, "o1", "k1");
  expect(core.version).toHaveBeenCalledWith(SAM, "o1", "k1", 1);
  expect(core.create).toHaveBeenCalledWith(SAM, "o1", "Review");
  expect(core.apply).toHaveBeenCalledWith(SAM, "o1", "k1", {
    pageVersion: 3,
    seen: 2,
  });
  expect(core.change).toHaveBeenCalledWith(SAM, "o1", "k1", { on: false });
  expect(core.remove).toHaveBeenCalledWith(SAM, "o1", "k1");
  expect(core.teams).toHaveBeenCalledWith("o1");
  expect(core.members).toHaveBeenCalledWith("o1");
  expect(core.waiting).toHaveBeenCalledWith(SAM, "o1", "s1");
  expect(core.accept).toHaveBeenCalledWith(SAM, "o1", "s1", "k1", 2);
});

const seat = (skillsWaiting: number) =>
  ({
    organization: "o1",
    id: "s1",
    state: "filled",
    terms: {
      version: 1,
      name: "Support",
      job: "",
      instructions: "",
      hidden: false,
      at: "2026-12-20T09:00:00Z",
    },
    accepted: null,
    declined: 0,
    keeper: "",
    teams: [],
    request: null,
    slug: "reg-s1",
    pc: null,
    since: "",
    removedAt: "",
    bot: "",
    personal: "",
    here: true,
    paused: Paused.$zero,
    bringAgain: false,
    skillsWaiting,
  }) as unknown as SeatView;

test("a skill is accepted where the Inbox's line of it is opened", async () => {
  const accept = vi.fn(async () => {});
  const skills = calls({
    accept,
    waiting: vi.fn(async () => [
      {
        skill: "k1",
        version: 2,
        name: "Review",
        body: "Read it twice.",
        appliedBy: SAM,
        appliedAt: "2026-12-20T09:00:00Z",
      },
    ]),
  });
  const core = stubCore({ skills, seats: async () => [seat(1)] });
  const answered = vi.fn();
  render(
    <WaitingAnswer
      core={core}
      seats={core}
      cowork={core}
      account={SAM}
      held={{ source: "seat_skills", id: "o1/s1" }}
      answered={answered}
    />,
  );

  fireEvent.click(await screen.findByRole("button", { name: "Accept" }));

  await waitFor(() => expect(answered).toHaveBeenCalled());
  expect(accept).toHaveBeenCalledWith(SAM, "o1", "s1", "k1", 2);
});

// A space whose Cowork has the skills' page and one under it.
function space() {
  const made = fakeCowork([
    coworkNode("Skills", NodeType.NodePage),
    coworkNode("Skills/Review", NodeType.NodePage, { body: "Read it twice." }),
  ]);
  const list = made.pages.list;
  made.pages.list = async (trashed) => {
    const read = await list(trashed);
    return {
      ...read,
      pages: read.pages.map((page) =>
        page.id === "n-Skills" ? { ...page, reserved: "skills" } : page,
      ),
    };
  };
  return made;
}

function cowork(skills: SkillCalls, shown = space(), open?: string) {
  const core = { coworkSpace: () => shown, skills };
  render(
    <Cowork
      openLink={() => {}}
      account={SAM}
      core={core}
      space="o1"
      title="Acme"
      opening={open ? { id: open } : undefined}
    />,
  );
}

test("the skills' page is read as the reserved one", async () => {
  const shown = space();
  localStorage.setItem("garam-desktop:language", "ko");
  const port = coworkPort(
    shown,
    "o1",
    () => SAM,
    (id) => id,
    SAM,
  );
  const pages = await port.all();
  expect(pages.map((page) => [page.title, page.reserved])).toEqual([
    ["스킬", "skills"],
    ["Review", undefined],
  ]);
  expect(await port.findPages("스")).toEqual([
    { id: "n-Skills", name: "스킬" },
  ]);
});

test("a skill's page says which version the bots use", async () => {
  const skills = calls();
  cowork(skills, space(), "n-Skills/Review");

  expect(await screen.findByText(/Bots still use version v2/)).toBeDefined();
  expect(skills.skill).toHaveBeenCalledWith(SAM, "o1", "n-Skills/Review");
});

test("the tree's Skills line makes the first skill", async () => {
  const skills = calls({
    list: vi.fn(async () => ({ mayApply: true, items: [] })),
  });
  cowork(skills, fakeCowork([coworkNode("Readme", NodeType.NodePage)]));

  fireEvent.click(await screen.findByRole("treeitem", { name: /Skills/ }));
  fireEvent.click(await screen.findByRole("button", { name: "New skill" }));
  fireEvent.change(await screen.findByLabelText("Name"), {
    target: { value: "Review" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Create" }));

  await waitFor(() =>
    expect(skills.create).toHaveBeenCalledWith(SAM, "o1", "Review"),
  );
});

test("the tree has no Skills line where the server has none", async () => {
  cowork(
    calls({ list: unsupported }),
    fakeCowork([coworkNode("Readme", NodeType.NodePage)]),
  );
  await screen.findByRole("treeitem", { name: /Readme/ });
  await act(async () => {});
  expect(screen.queryByRole("treeitem", { name: /Skills/ })).toBeNull();
});

// Terms and skills are accepted apart: the request says both wait.
test("a seat's changed terms say how many skills wait too", () => {
  const core = stubCore();
  render(
    <InboxSeat
      core={core}
      seat={seat(2)}
      organization="Acme"
      bots={[]}
      addAccount={() => {}}
      done={() => {}}
    />,
  );
  expect(screen.getByText("Skills to accept: 2")).toBeDefined();
});

test("an organization come back to has its last answer while it is read again", async () => {
  const answers: Record<string, boolean> = { acme: true, other: false };
  let held: Promise<void> | undefined;
  const skills = calls({
    list: vi.fn(async (_account, org: string) => {
      await held;
      return { mayApply: answers[org] ?? false, items: [] };
    }),
  });
  const drawn: [string, boolean | undefined][] = [];
  function Menu({ org }: { org: string }) {
    const may = useSkills(skills, SAM, org).data?.mayApply;
    drawn.push([org, may]);
    return <p>{may === undefined ? "unread" : String(may)}</p>;
  }
  const { rerender } = render(<Menu org="acme" />);
  await screen.findByText("true");
  rerender(<Menu org="other" />);
  await screen.findByText("false");

  // It is still being read as it shows.
  let answer = () => {};
  held = new Promise<void>((done) => {
    answer = done;
  });
  rerender(<Menu org="acme" />);
  expect(screen.getByText("true")).toBeDefined();

  // What it answers now takes the place of what was kept.
  answers.acme = false;
  answer();
  await screen.findByText("false");
  expect(drawn).not.toContainEqual(["other", true]);
});

test("going to all bots and back keeps the bots named by themselves", async () => {
  const bots = ["grn:acme/iam/bot/ada"];
  const skills = calls({
    skill: vi.fn(async () => ({
      ...review,
      target: { teams: [], bots },
      versions: [],
    })) as unknown as SkillCalls["skill"],
    teams: vi.fn(async () => [
      {
        id: "dev",
        grn: "grn:acme/iam/group/dev",
        name: "Dev",
        parent: "",
        about: "",
        contact: "",
      },
    ]),
  });
  render(<Page skills={skills} />);

  fireEvent.click(await screen.findByRole("button", { name: "Change" }));
  fireEvent.click(screen.getByRole("radio", { name: "All bots" }));
  fireEvent.click(screen.getByRole("radio", { name: "Teams" }));
  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  await waitFor(() =>
    expect(skills.change).toHaveBeenCalledWith(SAM, "o1", "k1", {
      seen: 2,
      target: { teams: [], bots },
    }),
  );
});

// One skill's page, as the Skills screen draws it.
function Page({ skills }: { skills: SkillCalls }) {
  const env = useSkillsEnv();
  const port = useMemo(() => skillsPort(skills, SAM), [skills]);
  return (
    <SkillsProvider env={env}>
      <SkillPage
        port={port}
        org="o1"
        id="k1"
        back={() => {}}
        openPage={() => {}}
      />
    </SkillsProvider>
  );
}
