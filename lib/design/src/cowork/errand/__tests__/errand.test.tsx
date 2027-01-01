import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactElement } from "react";
import { describe, expect, it, vi } from "vitest";

import { AssignMenu } from "../assign-menu";
import { particles } from "../josa";
import { ErrandLine } from "../line";
import type { ErrandFaceOf } from "../face";
import type { Errand, ErrandQuestion } from "../model";
import { ErrandQuestionCard } from "../question-card";
import type { ErrandT } from "../words";
import { ErrandWrote } from "../wrote";

// Each word is itself and what it was given.
const t: ErrandT = (word, vars) =>
  [word, ...Object.values(vars ?? {})].join(" ");
const face = () => null;
const bot = { id: "haru", name: "Haru" };
const sam = { id: "sam", name: "Sam" };

const asked = (more: Partial<ErrandQuestion>): ErrandQuestion => ({
  id: "q",
  kind: "question",
  by: bot,
  at: 0,
  yours: true,
  ...more,
});

const card = (question: ErrandQuestion, mine = true, chat?: () => void) => {
  const answer = vi.fn();
  render(
    <ErrandQuestionCard
      question={question}
      mine={mine}
      answer={answer}
      chat={chat}
      face={face}
      t={t}
    />,
  );
  return answer;
};
const press = (name: string) =>
  userEvent.click(screen.getByRole("button", { name }));

describe("an errand's question", () => {
  it("sends the place of the bot's button", async () => {
    const answer = card(
      asked({
        text: "Right?",
        buttons: [
          { label: "Yes", kind: "primary" },
          { label: "No", kind: "default" },
        ],
      }),
    );
    await press("No");
    expect(answer).toHaveBeenCalledWith({ button: 1 });
  });

  it("lets a page be read by garam's own button", async () => {
    const answer = card(
      asked({
        kind: "read",
        text: "May I read it?",
        pages: [{ id: "p", title: "Prices" }],
        readers: [{ kind: "organization" }, { kind: "team", name: "Sales" }],
      }),
    );
    expect(screen.getByRole("listitem")).toHaveTextContent("Prices");
    expect(
      screen.getByText("errand.read.readers errand.read.organization, Sales"),
    ).toBeInTheDocument();
    await press("errand.read.let");
    expect(answer).toHaveBeenCalledWith({ press: "let" });
  });

  it("offers no leave to read a page the owner cannot open", () => {
    card(
      asked({
        kind: "read",
        pages: [{ id: "p", title: "", unreadable: true }],
      }),
    );
    expect(screen.getByRole("listitem")).toHaveTextContent("errand.read.page");
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("lets a page with no title be read, under the word for none", () => {
    card(asked({ kind: "read", pages: [{ id: "p", title: "" }], readers: [] }));
    expect(screen.getByRole("listitem")).toHaveTextContent(
      "errand.read.untitled",
    );
    expect(
      screen.getByRole("button", { name: "errand.read.let" }),
    ).toBeInTheDocument();
  });

  it("asks leave to copy a skill, with how long it is", async () => {
    const answer = card(asked({ kind: "copy", skill: "Invoices", length: 40 }));
    expect(screen.getByText("errand.copy.skill Invoices")).toBeInTheDocument();
    expect(screen.getByText("errand.copy.length 40")).toBeInTheDocument();
    await press("errand.copy.let");
    expect(answer).toHaveBeenCalledWith({ press: "let" });
  });

  it.each([
    ["read", "errand.read.let"],
    ["readers", "errand.readers.let"],
    ["copy", "errand.copy.let"],
  ] as const)(
    "lets a %s question only where let may be pressed",
    (kind, word) => {
      card(asked({ kind, presses: ["start_over"] }));
      expect(screen.queryByRole("button", { name: word })).toBeNull();
      cleanup();
      card(asked({ kind, presses: ["let"] }));
      expect(screen.getByRole("button", { name: word })).toBeInTheDocument();
    },
  );

  it("starts over only where start over may be pressed", () => {
    card(asked({ kind: "readers", presses: ["let"] }));
    expect(
      screen.queryByRole("button", { name: "errand.readers.startOver" }),
    ).toBeNull();
  });

  it.each(["read", "readers"] as const)(
    "says of a %s question that the readers are too many to name, and lets nobody",
    (kind) => {
      card(asked({ kind, pages: [{ id: "p", title: "Prices" }] }));
      expect(screen.getByText("errand.read.tooMany")).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: /\.let$/ })).toBeNull();
    },
  );

  it("says nothing of too many where nobody new would read", () => {
    card(
      asked({
        kind: "read",
        pages: [{ id: "p", title: "Prices" }],
        readers: [],
      }),
    );
    expect(screen.queryByText("errand.read.tooMany")).toBeNull();
    expect(screen.queryByText(/errand\.read\.readers/)).toBeNull();
  });

  it("can start over where the readers grew", async () => {
    const answer = card(asked({ kind: "readers" }));
    await press("errand.readers.startOver");
    expect(answer).toHaveBeenCalledWith({ press: "start_over" });
  });

  it("tells another reader only that the owner was asked", () => {
    card(
      asked({
        kind: "read",
        text: "May I read it?",
        yours: false,
        pages: [{ id: "p", title: "Prices" }],
      }),
      false,
    );
    expect(screen.getByText("errand.askedOwner")).toBeInTheDocument();
    expect(screen.queryByText("May I read it?")).toBeNull();
    expect(screen.queryByText("Prices")).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("shows what was handed back and goes on in the chat", async () => {
    const chat = vi.fn();
    card(
      asked({
        kind: "handed_back",
        handedBack: { done: "21 lines", left: "Not the rate", why: "No shell" },
      }),
      true,
      chat,
    );
    expect(screen.getByText("Not the rate")).toBeInTheDocument();
    expect(screen.getByText("21 lines No shell")).toBeInTheDocument();
    await press("errand.handedBack.chat Haru 와(과)");
    expect(chat).toHaveBeenCalled();
  });

  it("says to go on at the PC where no chat can be opened", () => {
    card(
      asked({
        kind: "handed_back",
        handedBack: { done: "", left: "All of it", why: "No shell" },
      }),
    );
    expect(screen.getByText("errand.handedBack.onPc Haru")).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("draws only the words of a kind it does not know", () => {
    card(
      asked({
        kind: "later" as ErrandQuestion["kind"],
        text: "Something new",
        buttons: [{ label: "Yes", kind: "primary" }],
      }),
    );
    expect(screen.getByText("Something new")).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("shows the answer it has and no button", () => {
    card(asked({ kind: "read", answer: { by: sam, at: 0, press: "let" } }));
    expect(screen.getByRole("status")).toHaveTextContent("errand.answered.let");
    expect(screen.queryByRole("button")).toBeNull();
  });
});

describe("what stands of an errand", () => {
  const errand: Errand = { id: "e", bot, owner: sam, state: "stopped" };

  it("offers its owner to start a stopped one again", async () => {
    const restart = vi.fn();
    render(
      <ErrandLine errand={errand} mine restart={restart} face={face} t={t} />,
    );
    await press("errand.restart");
    expect(restart).toHaveBeenCalled();
  });

  it("says why it stopped, and starts a paused bot with it", async () => {
    const restart = vi.fn();
    render(
      <ErrandLine
        errand={errand}
        mine
        why="The bot is paused"
        paused
        restart={restart}
        face={face}
        t={t}
      />,
    );
    expect(screen.getByText("The bot is paused")).toBeInTheDocument();
    await press("errand.resume");
    expect(restart).toHaveBeenCalled();
  });

  it("leads the owner of a held one to the sign-in it waits for", async () => {
    const open = vi.fn();
    const signIn = { label: "sign in", open };
    const waiting: Errand = { ...errand, state: "waiting" };
    const line = (mine: boolean, why?: string) => (
      <ErrandLine
        errand={waiting}
        mine={mine}
        why={why}
        signIn={signIn}
        face={face}
        t={t}
      />
    );
    const { rerender } = render(line(true, "Signed out"));
    await press("sign in");
    expect(open).toHaveBeenCalled();
    rerender(line(true));
    expect(screen.queryByRole("button")).toBeNull();
    rerender(line(false, "Signed out"));
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("offers a waiting one no button but that of its paused bot", () => {
    const waiting: Errand = { ...errand, state: "waiting" };
    render(<ErrandLine errand={waiting} mine why="Off" face={face} t={t} />);
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("tells anybody else the owner, and offers them nothing", () => {
    render(
      <ErrandLine
        errand={errand}
        mine={false}
        restart={vi.fn()}
        face={face}
        t={t}
      />,
    );
    expect(
      screen.getByText(
        (_, at) =>
          at?.tagName === "SPAN" &&
          at.textContent === "errand.others.stopped Haru 이(가) Sam",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("tells a state it does not know as given", () => {
    render(
      <ErrandLine
        errand={{ ...errand, state: "later" as Errand["state"] }}
        mine
        face={face}
        t={t}
      />,
    );
    expect(screen.getByText(/errand.state.given/)).toBeInTheDocument();
  });

  it("puts the particle the name takes", () => {
    expect(particles("하루")).toEqual({ ga: "가", eul: "를", wa: "와" });
    expect(particles("도윤")).toEqual({ ga: "이", eul: "을", wa: "과" });
    expect(particles("Haru").ga).toBe("이(가)");
  });

  it("names the bot and for whom it wrote", () => {
    render(<ErrandWrote bot={bot} owner={sam} face={face} t={t} />);
    expect(screen.getByText("Haru").parentElement).toHaveTextContent(
      "errand.wrote Haru 이(가) Sam 을(를)",
    );
  });
});

describe("an errand's bot", () => {
  const look = { color: "rose", tool: "pencil" };
  const haru = { ...bot, look };
  it.each<[string, (face: ErrandFaceOf) => ReactElement]>([
    [
      "question",
      (face) => (
        <ErrandQuestionCard
          question={asked({ by: haru, text: "Right?" })}
          mine
          answer={vi.fn()}
          face={face}
          t={t}
        />
      ),
    ],
    [
      "writing",
      (face) => <ErrandWrote bot={haru} owner={sam} face={face} t={t} />,
    ],
    [
      "line",
      (face) => (
        <ErrandLine
          errand={{ id: "e", bot: haru, owner: sam, state: "working" }}
          mine
          face={face}
          t={t}
        />
      ),
    ],
  ])("is drawn on its %s with the look garam answered", (_, of) => {
    const face = vi.fn(() => null);
    render(of(face));
    expect(face).toHaveBeenCalledWith("haru", 24, look);
  });
});

describe("the button that gives a task away", () => {
  const menu = (
    given?: string,
    more?: Partial<Parameters<typeof AssignMenu>[0]>,
  ) => {
    const pick = vi.fn();
    render(
      <AssignMenu
        bots={[
          {
            id: "off",
            name: "Off",
            line: "",
            status: "offline",
            unavailable: { why: "off" },
          },
          { id: "haru", name: "Haru", line: "Laptop", status: "online" },
        ]}
        given={given}
        pick={pick}
        release={vi.fn()}
        newBot={vi.fn()}
        face={face}
        t={t}
        {...more}
      />,
    );
    return pick;
  };

  it("lists those that cannot be picked last and picks at once", async () => {
    const pick = menu();
    await press("assign.action");
    const rows = screen.getAllByRole("option");
    expect(rows.map((r) => r.textContent)).toEqual([
      "HaruLaptop",
      "Offassign.off",
    ]);
    await userEvent.click(rows[0]!);
    expect(pick).toHaveBeenCalledWith("haru");
  });

  it("says it could not read the bots, and still takes one back", async () => {
    const retry = vi.fn();
    const release = vi.fn();
    menu("haru", { bots: [], list: "unread", retry, release });
    await press("assign.action");
    expect(screen.queryByText("assign.noBot")).toBeNull();
    await press("assign.retry");
    expect(retry).toHaveBeenCalled();
    await press("assign.release");
    expect(release).toHaveBeenCalled();
  });

  it("says nothing of having no bot while they are read", async () => {
    menu(undefined, { bots: [], list: "reading" });
    await press("assign.action");
    expect(screen.queryByText("assign.noBot")).toBeNull();
  });

  it("says why where it is blocked, and takes nothing while busy", () => {
    menu(undefined, { blocked: true });
    expect(
      screen.getByRole("button", { name: "assign.action" }),
    ).toHaveAccessibleDescription("assign.blocked");
  });

  it("is not opened while something is being done", () => {
    menu(undefined, { busy: true });
    expect(screen.getByRole("button")).toHaveAttribute("aria-disabled", "true");
  });

  it("rises from the bottom on a phone", async () => {
    vi.stubGlobal("matchMedia", () => ({
      matches: true,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    }));
    menu();
    await press("assign.action");
    expect(screen.getByRole("dialog", { name: "assign.list" })).toHaveAttribute(
      "data-side",
      "bottom",
    );
    vi.unstubAllGlobals();
  });
});
