import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { ClusterState } from "./ClusterState";

afterEach(cleanup);

const core = (provisioning: string, runtime: string) => ({
  computers: async () => ({
    clusters: [],
    bots: [
      {
        id: "b1",
        name: "Cleo",
        cluster: "c1",
        provisioning,
        runtime,
        since: "",
      },
    ],
  }),
});

test.each([
  ["failed", "unknown", "Its workspace couldn’t be set up."],
  ["pending", "unknown", "Its workspace is being set up."],
  ["ready", "disconnected", "The connection to its cluster is lost."],
  ["provisioned", "unknown", "Its workspace isn’t running yet."],
])(
  "a bot that is %s and %s says why it can’t answer",
  async (provisioning, runtime, words) => {
    render(
      <ClusterState core={core(provisioning, runtime)} org="o1" id="b1" />,
    );
    expect((await screen.findByRole("status")).textContent).toBe(words);
  },
);

test("a bot that is as it should be is said nothing of", async () => {
  const read = core("ready", "connected");
  render(<ClusterState core={read} org="o1" id="b1" />);
  await read.computers();
  expect(screen.queryByRole("status")).toBeNull();
});

test("a read that fails is said, not left empty", async () => {
  const read = {
    computers: async () => {
      throw new Error("unreachable");
    },
  };
  render(<ClusterState core={read} org="o1" id="b1" />);
  expect((await screen.findByRole("status")).textContent).toBe(
    "Couldn’t read its state.",
  );
});
