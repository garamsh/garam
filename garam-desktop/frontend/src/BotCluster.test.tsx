import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { BotCluster } from "./BotCluster";
import type { Core } from "./place";
import { stubCore } from "./stubCore";

afterEach(cleanup);

const show = (core: Core, bot = "mira") =>
  render(<BotCluster core={core} bot={bot} />);

test("says a bot lives on this PC until it is placed, and places it from here", async () => {
  const placeOnCluster = vi.fn(async (name: string) => ({
    bot: { name, generation: 1 },
    notHosted: [],
  }));
  let held: { name: string; generation: number }[] = [];
  show(
    stubCore({
      clusterBots: async () => held,
      placeOnCluster: async (name) => {
        held = [{ name, generation: 1 }];
        return placeOnCluster(name);
      },
    }),
  );

  expect(await screen.findByText("On this PC, as is.")).toBeDefined();
  expect(screen.queryByText(/On the default cluster/)).toBeNull();
  fireEvent.click(
    await screen.findByRole("button", { name: "Place on the default cluster" }),
  );

  expect(
    await screen.findByText("Placed on the default cluster."),
  ).toBeDefined();
  expect(placeOnCluster).toHaveBeenCalledWith("mira");
  expect(
    await screen.findByText(/On the default cluster, isolated/),
  ).toBeDefined();
  expect(
    screen.getByRole("button", {
      name: "Send the current settings to the cluster",
    }),
  ).toBeDefined();
});

test("says what a cluster cannot host and stayed on this PC", async () => {
  show(
    stubCore({
      placeOnCluster: async (name) => ({
        bot: { name, generation: 1 },
        notHosted: ["hub", "secrets", "workspace"],
      }),
    }),
  );

  fireEvent.click(
    await screen.findByRole("button", { name: "Place on the default cluster" }),
  );

  expect(
    await screen.findByText("Stayed on this PC, which a cluster cannot host:"),
  ).toBeDefined();
  expect(screen.getByText("the hub’s tools")).toBeDefined();
  expect(screen.getByText("secrets kept on this PC")).toBeDefined();
  expect(screen.getByText(/the home workspace’s size/)).toBeDefined();
});

test("takes a placed bot off the cluster and the bot stays on this PC", async () => {
  let held = [{ name: "mira", generation: 2 }];
  const removeFromCluster = vi.fn(async () => {
    held = [];
  });
  show(stubCore({ clusterBots: async () => held, removeFromCluster }));

  fireEvent.click(
    await screen.findByRole("button", { name: "Take off the default cluster" }),
  );

  expect(
    await screen.findByText(/Taken off the default cluster/),
  ).toBeDefined();
  expect(removeFromCluster).toHaveBeenCalledWith("mira");
  expect(await screen.findByText("On this PC, as is.")).toBeDefined();
  expect(
    await screen.findByRole("button", { name: "Place on the default cluster" }),
  ).toBeDefined();
});

test("shows why a placement was refused and does not claim it", async () => {
  show(
    stubCore({
      placeOnCluster: async () => {
        throw new Error("the plan admits no more bots");
      },
    }),
  );

  fireEvent.click(
    await screen.findByRole("button", { name: "Place on the default cluster" }),
  );

  expect(
    await screen.findByText(
      /Couldn’t place it: .*the plan admits no more bots/,
    ),
  ).toBeDefined();
  expect(screen.queryByText("Placed on the default cluster.")).toBeNull();
});

test("asks a signed-out person to sign in and offers no placement", async () => {
  show(stubCore({ signedIn: async () => false }));

  expect(
    await screen.findByText(
      "Sign in to place this bot on the default cluster.",
    ),
  ).toBeDefined();
  expect(
    screen.queryByRole("button", { name: "Place on the default cluster" }),
  ).toBeNull();
});

test("a failed send-again says why and the bot still shows as placed", async () => {
  show(
    stubCore({
      clusterBots: async () => [{ name: "mira", generation: 2 }],
      placeOnCluster: async () => {
        throw new Error("the plan admits no more bots");
      },
    }),
  );

  fireEvent.click(
    await screen.findByRole("button", {
      name: "Send the current settings to the cluster",
    }),
  );

  expect(
    await screen.findByText(
      /Couldn’t place it: .*the plan admits no more bots/,
    ),
  ).toBeDefined();
  expect(screen.getByText(/On the default cluster, isolated/)).toBeDefined();
  expect(
    screen.getByRole("button", { name: "Take off the default cluster" }),
  ).toBeDefined();
});

test("a failed take-off says why and the bot still shows as placed", async () => {
  show(
    stubCore({
      clusterBots: async () => [{ name: "mira", generation: 1 }],
      removeFromCluster: async () => {
        throw new Error("the platform is down");
      },
    }),
  );

  fireEvent.click(
    await screen.findByRole("button", { name: "Take off the default cluster" }),
  );

  expect(
    await screen.findByText(/Couldn’t take it off: .*the platform is down/),
  ).toBeDefined();
  expect(screen.queryByText(/Taken off the default cluster/)).toBeNull();
  expect(screen.getByText(/On the default cluster, isolated/)).toBeDefined();
});

test("says the cluster could not be read, and offers placing all the same", async () => {
  show(
    stubCore({
      clusterBots: async () => {
        throw new Error("the platform is down");
      },
    }),
  );

  expect(
    await screen.findByText(
      /Couldn’t read the default cluster: .*the platform is down/,
    ),
  ).toBeDefined();
  expect(
    screen.getByRole("button", { name: "Place on the default cluster" }),
  ).toBeDefined();
});

test("places a bot on a cluster the person registered, chosen beside the default one", async () => {
  const lab = {
    installation: "garam-bot-connector",
    instance: "lab1",
    name: "home lab",
  };
  let held: { name: string; generation: number }[] = [];
  const placeOnCluster = vi.fn(async (name: string) => {
    held = [{ name, generation: 1 }];
    return { bot: { name, generation: 1 }, notHosted: [] };
  });
  const clusterBots = vi.fn(async () => held);
  show(stubCore({ clusters: async () => [lab], clusterBots, placeOnCluster }));

  fireEvent.change(await screen.findByLabelText("Place it on"), {
    target: { value: "lab1" },
  });
  fireEvent.click(
    await screen.findByRole("button", { name: "Place on home lab" }),
  );

  expect(await screen.findByText("Placed on home lab.")).toBeDefined();
  expect(placeOnCluster).toHaveBeenCalledWith("mira", lab);
  expect(clusterBots).toHaveBeenCalledWith(lab);
  expect(
    await screen.findByText(/On home lab, a cluster you registered/),
  ).toBeDefined();
});

test("offers no choice while the person registered no cluster", async () => {
  show(stubCore());

  expect(await screen.findByText("On this PC, as is.")).toBeDefined();
  expect(screen.queryByLabelText("Place it on")).toBeNull();
});
