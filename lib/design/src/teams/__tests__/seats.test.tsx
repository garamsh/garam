import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { type TeamSeat, TeamsProvider, type TeamsEnv } from "../env";
import type { TeamsPort } from "../port";
import { TeamsScreen } from "../teams";
import { forgetHanded, putHanded } from "../../hooks/use-handed";

const seat = (name: string): TeamSeat => ({
  id: name,
  name,
  job: "Answers",
  state: "empty",
  notes: [],
  more: `more ${name}`,
  actions: [],
});

const env: TeamsEnv = {
  t: (word) => word,
  why: (error) => (error as Error).message,
  looks: new Map(),
  seats: {
    vacant: (count) => `vacant ${count}`,
    of: () => [seat("Desk")],
    loose: [seat("Night")],
  },
};

const port = {
  teams: () =>
    Promise.resolve([{ id: "t1", grn: "g1", name: "Sales", parent: "" }]),
  teamMembers: () => Promise.resolve(["u1"]),
  members: () =>
    Promise.resolve([{ id: "u1", name: "Sam", role: "member", you: true }]),
  teamBots: () => Promise.resolve([]),
  presence: () => Promise.resolve([]),
} as unknown as TeamsPort;

const show = (team?: string, more: Partial<TeamsEnv> = {}) =>
  render(
    <TeamsProvider env={{ ...env, ...more }}>
      <TeamsScreen
        port={port}
        org="acme"
        part="dashboard"
        show={() => {}}
        showMember={() => {}}
        at={{ team, go: () => {} }}
      >
        {null}
      </TeamsScreen>
    </TeamsProvider>,
  );

describe("the seats no bot is in", () => {
  it("stand apart from a team's members, under their count", async () => {
    show("t1");

    const vacant = await screen.findByRole("region", { name: "vacant 1" });
    expect(within(vacant).getByText("Desk")).toBeInTheDocument();
    const members = screen.getByRole("list", { name: "team.members" });
    expect(within(members).queryByText("Desk")).not.toBeInTheDocument();
    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: "team.kind.people" }));
    expect(screen.queryByText("Desk")).not.toBeInTheDocument();
  });

  it("of no team stand with who no team holds", async () => {
    show();

    const loose = await screen.findByRole("region", {
      name: "team.unassigned",
    });
    expect(
      within(within(loose).getByRole("region", { name: "vacant 1" })).getByText(
        "Night",
      ),
    ).toBeInTheDocument();
  });
});

describe("a team's tabs", () => {
  it("show its skills beside its members, by keyboard", async () => {
    show("t1", { skills: (team) => <p>skills of {team.name}</p> });
    const user = userEvent.setup();

    const members = await screen.findByRole("tab", { name: /team.members/ });
    expect(screen.getByText("skills of Sales")).not.toBeVisible();
    members.focus();
    await user.keyboard("{ArrowRight}");
    expect(screen.getByText("skills of Sales")).toBeVisible();
    expect(
      screen.queryByRole("list", { name: "team.members" }),
    ).not.toBeInTheDocument();
  });
});

describe("a team's page", () => {
  it("is as wide and its head as tall on either tab", async () => {
    show("t1", { skills: (team) => <p>skills of {team.name}</p> });
    const user = userEvent.setup();
    const tab = await screen.findByRole("tab", { name: /team.skills/ });
    const drawn = () => {
      const page = document.querySelector("[data-team-page]")!;
      const mail = screen.getByRole("button", { name: "team.mail.action" });
      return [page.className, mail.className.match(/(?<![:-])h-[\d.]+/g)];
    };
    const before = drawn();

    await user.click(tab);

    expect(drawn()).toEqual(before);
  });
});

describe("a team's tab put from outside", () => {
  it.each([
    ["skills", "team.skills"],
    ["elsewhere", "team.members"],
  ])("%s shows %s", async (put, name) => {
    putHanded("team.tab t1", put);
    show("t1", { skills: (team) => <p>skills of {team.name}</p> });

    const tab = await screen.findByRole("tab", { name: new RegExp(name) });
    expect(tab).toHaveAttribute("aria-selected", "true");
    forgetHanded();
  });
});
