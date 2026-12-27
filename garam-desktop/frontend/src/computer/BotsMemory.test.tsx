import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";

import { BotsMemory } from "./BotsMemory";
import { type DaemonStatus, ListingState } from "../core/place";

afterEach(cleanup);

const GIB = 2 ** 30;
const memory = {
  limitBytes: 16 * GIB,
  defaultBytes: 16 * GIB,
  minBytes: GIB,
  maxBytes: 32 * GIB,
};
const ready = { name: "host-sandbox", ready: true };
const answered = { state: ListingState.ListingRead } as DaemonStatus;

const core = () => ({
  daemonStatus: vi.fn(async () => answered),
  setBotsMemory: vi.fn(async (_limit: number) => {}),
});

const open = () =>
  fireEvent.keyDown(
    screen.getByRole("combobox", { name: "Memory limit of all bots" }),
    { key: "ArrowDown" },
  );

it("sets the number chosen and reads the daemon again", async () => {
  const c = core();
  const read = vi.fn();
  render(
    <BotsMemory memory={memory} providers={[ready]} core={c} read={read} />,
  );
  expect(screen.getByRole("combobox").textContent).toBe("16 GiB (default)");

  open();
  expect(screen.queryByRole("option", { name: "48 GiB" })).toBeNull();
  fireEvent.click(screen.getByRole("option", { name: "8 GiB" }));

  await waitFor(() => expect(read).toHaveBeenCalledWith(answered));
  expect(c.setBotsMemory).toHaveBeenCalledWith(8 * GIB);
});

it("asks for the PC’s own number as 0", async () => {
  const c = core();
  render(
    <BotsMemory
      memory={{ ...memory, limitBytes: 8 * GIB }}
      providers={[ready]}
      core={c}
      read={() => {}}
    />,
  );

  open();
  fireEvent.click(screen.getByRole("option", { name: "16 GiB (default)" }));

  await waitFor(() => expect(c.setBotsMemory).toHaveBeenCalledWith(0));
});

it("says why a limit was not changed", async () => {
  const c = core();
  c.setBotsMemory.mockRejectedValueOnce(new Error("Refused."));
  render(
    <BotsMemory memory={memory} providers={[ready]} core={c} read={() => {}} />,
  );

  open();
  fireEvent.click(screen.getByRole("option", { name: "8 GiB" }));

  expect((await screen.findByRole("alert")).textContent).toContain("Refused.");
});

it("says why this PC lets garam limit nothing", () => {
  const c = core();
  const one = (unlimitedReason: string) => ({
    ...ready,
    unlimited: "the daemon’s own words",
    unlimitedReason,
  });
  const { rerender } = render(
    <BotsMemory
      memory={undefined}
      providers={[one("noMemoryController")]}
      core={c}
      read={() => {}}
    />,
  );
  expect(screen.getByRole("status").textContent).toContain(
    "no memory controller",
  );
  expect(screen.queryByRole("combobox")).toBeNull();

  rerender(
    <BotsMemory
      memory={undefined}
      providers={[one("somethingNewer")]}
      core={c}
      read={() => {}}
    />,
  );
  expect(screen.getByRole("status").textContent).toContain(
    "the daemon’s own words",
  );
});

it("has no row where the daemon says neither", () => {
  const { container } = render(
    <BotsMemory
      memory={undefined}
      providers={[ready]}
      core={core()}
      read={() => {}}
    />,
  );
  expect(container.textContent).toBe("");
});
