import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import { forgetHeld, HeldFor } from "../../hooks/use-held";
import { TeamsProvider, type TeamsEnv } from "../env";
import type { TeamsPort } from "../port";
import { useTeams } from "../use-teams";

afterEach(() => {
  cleanup();
  forgetHeld();
});

const env = {
  t: (word: string) => word,
  why: (error: unknown) => (error as Error).message,
  looks: new Map(),
} as unknown as TeamsEnv;

const answering: TeamsPort = {
  teams: async () => [{ id: "t1", grn: "g1", name: "Sales", parent: "" }],
  teamMembers: async () => ["u1"],
  members: async () => [{ id: "u1", name: "Sam", role: "owner", you: true }],
  teamBots: async () => [],
  presence: async () => [],
  denied: async () => new Set(["create"]),
} as unknown as TeamsPort;

const silent: TeamsPort = {
  ...answering,
  teams: () => new Promise(() => {}),
};

const refusing: TeamsPort = {
  ...answering,
  teams: async () => {
    throw new Error("forbidden");
  },
};

function Read({ port, org }: { port: TeamsPort; org: string }) {
  const work = useTeams(port, org);
  return (
    <p>
      {[
        work.teams?.map((team) => team.name).join() ?? "reading",
        work.members
          .get("t1")
          ?.map((id) => work.person(id).name)
          .join() ?? "nobody",
        work.may("create") ? "may" : "may not",
        work.failure ?? "",
      ].join(" | ")}
    </p>
  );
}

const open = (port: TeamsPort, account = "sam", org = "o1") =>
  render(
    <HeldFor account={account}>
      <TeamsProvider env={env}>
        <Read port={port} org={org} />
      </TeamsProvider>
    </HeldFor>,
  );

const whole = "Sales | Sam | may not |";

describe("the teams come back to", () => {
  it("are drawn as they were read before the port answers again", async () => {
    const first = open(answering);
    await screen.findByText(whole);
    first.unmount();

    open(silent);

    expect(screen.getByText(whole)).toBeInTheDocument();
  });

  it("are not drawn for another account or organization", async () => {
    const first = open(answering);
    await screen.findByText(whole);
    first.unmount();

    const second = open(silent, "kim");
    expect(screen.getByText("reading | nobody | may |")).toBeInTheDocument();
    second.unmount();

    open(silent, "sam", "o2");
    expect(screen.getByText("reading | nobody | may |")).toBeInTheDocument();
  });

  it("are not held once a read of them fails", async () => {
    const first = open(answering);
    await screen.findByText(whole);
    first.unmount();
    const second = open(refusing);
    await screen.findByText(/forbidden/);
    second.unmount();

    open(silent);

    expect(screen.getByText("reading | nobody | may |")).toBeInTheDocument();
  });
});
