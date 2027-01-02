import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { type TeamsEnv, TeamsProvider } from "../env";
import type { Home } from "../home";
import type { TeamsPort } from "../port";
import { TeamsScreen, type TeamsPart } from "../teams";

const env: TeamsEnv = {
  t: (word) => word,
  why: (error) => (error as Error).message,
  looks: new Map(),
};

const port = {
  teams: () =>
    Promise.resolve([
      { id: "t1", grn: "g1", name: "Sales", parent: "" },
      { id: "t2", grn: "g2", name: "Shop", parent: "g1" },
    ]),
  teamMembers: (_: string, team: string) =>
    Promise.resolve(team === "t1" ? ["u1", "u2", "u3", "u4"] : ["u5"]),
  members: () =>
    Promise.resolve(
      ["Ann", "Bo", "Cy", "Di", "Ed"].map((name, at) => ({
        id: `u${at + 1}`,
        name,
        role: "member",
        you: false,
      })),
    ),
  teamBots: () => Promise.resolve([]),
  presence: () =>
    Promise.resolve([{ who: "u4", status: "working", doing: "Quote" }]),
} as unknown as TeamsPort;

const mine = {
  person: { id: "b1", name: "Nari", bot: true, about: "Picks reading" },
  open: vi.fn(),
};

const home: Home = {
  t: (word) => word,
  header: (action) => <div>{action}</div>,
  mine: { bots: [mine], open: vi.fn() },
  newBot: vi.fn(),
};

const showPart = vi.fn();
const showMember = vi.fn();
const show = (
  part: TeamsPart = "dashboard",
  more: Partial<Home> = {},
  team?: string,
) =>
  render(
    <TeamsProvider env={env}>
      <TeamsScreen
        port={port}
        org="acme"
        part={part}
        show={showPart}
        showMember={showMember}
        at={{ team, go: () => {} }}
        home={{ ...home, ...more }}
      >
        {null}
      </TeamsScreen>
    </TeamsProvider>,
  );

const block = (name: string) => screen.findByRole("listitem", { name });

beforeEach(() => vi.clearAllMocks());

describe("people and bots as blocks", () => {
  it("draws the account's own bots before the teams", async () => {
    show();

    await block("Sales");
    const blocks = within(
      screen.getByRole("list", { name: "team.list" }),
    ).getAllByRole("heading");
    expect(blocks.map((one) => one.textContent)).toEqual([
      "home.mine1",
      "Sales4",
    ]);
  });

  it("names three members, the one at work first with what it is on", async () => {
    show();

    const sales = await block("Sales");
    await within(sales).findByText("Di");
    expect(
      within(sales)
        .getAllByRole("listitem")
        .map((one) => one.textContent),
    ).toEqual([
      expect.stringContaining("DiQuote"),
      expect.stringContaining("Ann"),
      expect.stringContaining("Bo"),
    ]);
    expect(within(sales).queryByText("Cy")).not.toBeInTheDocument();
  });

  it("names the teams under one in its last line", async () => {
    show();

    const sales = await block("Sales");
    expect(
      await within(sales).findByRole("button", { name: "team.under Shop" }),
    ).toBeInTheDocument();
  });

  it("opens a bot from its row and all of them from the title", async () => {
    show();
    const user = userEvent.setup();
    const own = await block("home.mine");

    await user.click(within(own).getByRole("button", { name: /Nari/ }));
    expect(mine.open).toHaveBeenCalledOnce();
    expect(home.mine?.open).not.toHaveBeenCalled();
    await user.click(within(own).getByRole("button", { name: /^home\.mine/ }));
    expect(home.mine?.open).toHaveBeenCalledOnce();
  });

  it("draws no block for an account with no bots", async () => {
    show("dashboard", { mine: undefined });

    await block("Sales");
    expect(
      screen.queryByRole("listitem", { name: "home.mine" }),
    ).not.toBeInTheDocument();
  });

  it("lists every member in the list view", async () => {
    show("teams");

    const sales = await block("Sales");
    expect(await within(sales).findByText("Cy")).toBeInTheDocument();
    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: "home.view.blocks" }));
    expect(showPart).toHaveBeenCalledWith("dashboard");
  });

  it("offers to add only what may be done", async () => {
    show();
    await block("Sales");

    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: "home.add" }));
    expect(
      screen.getAllByRole("menuitem").map((one) => one.textContent),
    ).toEqual(["home.add.bot", "home.add.team"]);
  });
});

describe("a team's page", () => {
  it("lists its own members, the teams under it and its skills", async () => {
    show("dashboard", { skills: (team) => <p>skills of {team.name}</p> }, "t1");

    const members = await screen.findByRole("list", { name: "home.members" });
    expect(within(members).getAllByRole("listitem")).toHaveLength(4);
    expect(within(members).queryByText("Ed")).not.toBeInTheDocument();
    const under = screen.getByRole("list", { name: "team.under" });
    expect(
      within(under).getByRole("button", { name: /Shop/ }),
    ).toHaveTextContent("ShopEd");
    expect(screen.getByText("skills of Sales")).toBeInTheDocument();
  });

  it("offers a message and the team's menu at its top", async () => {
    show("dashboard", {}, "t1");
    const user = userEvent.setup();

    await screen.findByRole("list", { name: "home.members" });
    expect(
      screen.getByRole("button", { name: "home.message" }),
    ).toBeInTheDocument();
    await user.click(
      screen.getAllByRole("button", { name: "team.actions" })[0],
    );
    expect(
      screen.getAllByRole("menuitem").map((one) => one.textContent),
    ).toEqual([
      "team.add.action",
      "team.create.under",
      "team.rename.action",
      "team.move.action",
      "team.delete.action",
    ]);
  });
});
