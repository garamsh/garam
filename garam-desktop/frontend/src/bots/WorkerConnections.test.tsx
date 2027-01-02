// @vitest-environment jsdom
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";

import { BotConnectors } from "./BotConnectors";
import type { Core } from "../core/place";
import { stubCore } from "../testing/stubCore";

afterEach(cleanup);

const team = { name: "team", provider: "slack" };

const draw = (over: Partial<Core>, workersOn = true) => {
  const core: Core = { ...stubCore(), ...over };
  const view = render(
    <BotConnectors core={core} bot="ada" workersOn={workersOn} />,
  );
  return { core, view };
};

const named = (name: string) => ({
  name: `Give ${name} to workers too`,
});

test("shows what is kept from the workers and turns it on again", async () => {
  const setConnectionForWorkers = vi.fn(async () => {});
  draw({
    workerConnections: async () => [team],
    connectionsKeptFromWorkers: async () => ["team"],
    setConnectionForWorkers,
  });

  const toggle = await screen.findByRole("switch", named("team"));
  expect(toggle.getAttribute("aria-checked")).toBe("false");
  await userEvent.setup().click(toggle);

  expect(setConnectionForWorkers).toHaveBeenCalledWith("team", "ada", true);
  await waitFor(() => expect(toggle.getAttribute("aria-checked")).toBe("true"));
});

test("reads the organization's connections once", async () => {
  const workerConnections = vi.fn(async () => [team]);
  const core: Core = { ...stubCore(), workerConnections };
  const view = render(<BotConnectors core={core} bot="ada" workersOn />);

  await userEvent
    .setup()
    .click(await screen.findByRole("switch", named("team")));
  view.rerender(<BotConnectors core={core} bot="ada" workersOn />);

  expect(workerConnections).toHaveBeenCalledTimes(1);
});

test("says they were not read, and changes nothing saved", async () => {
  const setConnectionForWorkers = vi.fn(async () => {});
  draw({
    workerConnections: async () => {
      throw new Error("offline");
    },
    setConnectionForWorkers,
  });

  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toContain(
    "Couldn’t read the organization’s connections",
  );
  expect(screen.queryByRole("switch")).toBeNull();
  expect(setConnectionForWorkers).not.toHaveBeenCalled();
});

// The service answers none to anyone but the bot's owner.
test("shows no switch where none is answered", async () => {
  const workerConnections = vi.fn(async () => []);
  draw({ workerConnections });

  await waitFor(() => expect(workerConnections).toHaveBeenCalled());
  expect(screen.queryByRole("switch")).toBeNull();
  expect(screen.queryByText("Organization connections")).toBeNull();
});

test("asks garam nothing where workers are not on", async () => {
  const workerConnections = vi.fn(async () => [team]);
  draw({ workerConnections }, false);

  expect(await screen.findByText("No connectors yet.")).toBeTruthy();
  expect(workerConnections).not.toHaveBeenCalled();
});
