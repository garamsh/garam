import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";

import { EarlierModeAnnounce, EarlierModeRow } from "./EarlierMode";
import { ListingState, SwitchOutcome } from "../core/place";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

// A PC whose old setting is there until a switch of the app removes it.
function core(daemon: { developerMode: boolean; unisolated?: string[] }) {
  let kept = true;
  const done = async () => {
    kept = false;
    return { outcome: SwitchOutcome.Switched };
  };
  return {
    earlierMode: vi.fn(async () => kept),
    endEarlierMode: vi.fn(done),
    turnIsolationOffAll: vi.fn(async (_bots: string[], _stop: boolean) =>
      done(),
    ),
    daemonStatus: vi.fn(async () => ({
      state: ListingState.ListingRead,
      detail: "",
      user: "",
      daemonOlder: false,
      status: daemon as never,
    })),
    listBots: vi.fn(
      async () => ({ bots: [{ name: "p1" }, { name: "p2" }] }) as never,
    ),
    participants: vi.fn(async () => [
      { id: "p1", kind: "bot", name: "Mira" } as never,
      { id: "p2", kind: "bot", name: "Noah" } as never,
    ]),
  };
}

it("asks which bots run without isolation, none chosen", async () => {
  const c = core({ developerMode: false });
  render(<EarlierModeAnnounce core={c} />);

  const mira = await screen.findByRole("checkbox", { name: "Mira" });
  const act = screen.getByRole("button", { name: "Turn off isolation" });
  expect((mira as HTMLInputElement).checked).toBe(false);
  expect((act as HTMLButtonElement).disabled).toBe(true);
  await userEvent.click(mira);
  await userEvent.click(screen.getByRole("checkbox", { name: "Noah" }));
  await userEvent.click(act);

  expect(c.turnIsolationOffAll).toHaveBeenCalledExactlyOnceWith(
    ["p1", "p2"],
    false,
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

it("announces once, and Settings keeps the notice until it is ended", async () => {
  const c = core({ developerMode: false });
  const first = render(<EarlierModeAnnounce core={c} />);
  await userEvent.click(await screen.findByRole("button", { name: "Later" }));
  first.unmount();

  render(<EarlierModeAnnounce core={c} />);
  await waitFor(() => expect(c.daemonStatus).toHaveBeenCalledTimes(2));
  expect(screen.queryByRole("dialog")).toBeNull();
  cleanup();

  render(<EarlierModeRow core={c} />);
  expect(await screen.findByText(/earlier version of garam/)).toBeDefined();
  await userEvent.click(screen.getByRole("button", { name: "Choose…" }));
  await userEvent.click(
    screen.getByRole("button", { name: "Keep all isolated" }),
  );

  expect(c.endEarlierMode).toHaveBeenCalledOnce();
  await waitFor(() =>
    expect(screen.queryByText(/earlier version of garam/)).toBeNull(),
  );
});

it("says why a bot was not opened, and stops its task where told to", async () => {
  const c = core({ developerMode: false });
  c.turnIsolationOffAll.mockResolvedValueOnce({
    outcome: SwitchOutcome.SwitchBusy,
    bot: "p1",
  } as never);
  render(<EarlierModeAnnounce core={c} />);

  await userEvent.click(await screen.findByRole("checkbox", { name: "Mira" }));
  await userEvent.click(
    screen.getByRole("button", { name: "Turn off isolation" }),
  );
  expect((await screen.findByRole("alert")).textContent).toContain("Mira");
  await userEvent.click(screen.getByRole("button", { name: "Stop it now" }));

  expect(c.turnIsolationOffAll).toHaveBeenLastCalledWith(["p1"], true);
});

it("says nothing while the earlier daemon still runs in the mode", async () => {
  const c = core({ developerMode: true });
  render(<EarlierModeRow core={c} />);

  await waitFor(() => expect(c.daemonStatus).toHaveBeenCalled());
  expect(screen.queryByText(/earlier version of garam/)).toBeNull();
});
