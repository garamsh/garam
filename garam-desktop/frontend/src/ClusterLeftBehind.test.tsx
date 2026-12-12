import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { ClusterLeftBehind } from "./ClusterLeftBehind";
import { stubCore } from "./stubCore";

afterEach(cleanup);

test("lists a bot the cluster holds and this PC does not, and takes it off", async () => {
  let held = [
    { name: "mira", generation: 1 },
    { name: "kai", generation: 3 },
  ];
  const removeFromCluster = vi.fn(async (name: string) => {
    held = held.filter((b) => b.name !== name);
  });
  render(
    <ClusterLeftBehind
      core={stubCore({ clusterBots: async () => held, removeFromCluster })}
      bots={["mira"]}
    />,
  );

  expect(
    await screen.findByText(/kai is declared on the default cluster/),
  ).toBeDefined();
  expect(screen.queryByText(/mira is declared/)).toBeNull();
  fireEvent.click(
    screen.getByRole("button", { name: "Take kai off the default cluster" }),
  );

  expect(removeFromCluster).toHaveBeenCalledWith("kai");
  await vi.waitFor(() =>
    expect(screen.queryByText(/kai is declared/)).toBeNull(),
  );
});

test("shows nothing where every placed bot is on this PC", async () => {
  const { container } = render(
    <ClusterLeftBehind
      core={stubCore({
        clusterBots: async () => [{ name: "mira", generation: 1 }],
      })}
      bots={["mira"]}
    />,
  );

  await vi.waitFor(() => expect(container.textContent).toBe(""));
});

test("says why a take-off failed and keeps the bot listed", async () => {
  render(
    <ClusterLeftBehind
      core={stubCore({
        clusterBots: async () => [{ name: "kai", generation: 1 }],
        removeFromCluster: async () => {
          throw new Error("the platform is down");
        },
      })}
      bots={[]}
    />,
  );

  fireEvent.click(
    await screen.findByRole("button", {
      name: "Take kai off the default cluster",
    }),
  );

  expect(
    await screen.findByText(/Couldn’t take it off: .*the platform is down/),
  ).toBeDefined();
  expect(screen.getByText(/kai is declared/)).toBeDefined();
});
