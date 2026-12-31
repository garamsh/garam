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
    previewIsolationOff: vi.fn(async (_bot: string) => ({
      outcome: SwitchOutcome.SwitchReady,
    })),
    readBot: vi.fn(
      async (_bot: string) =>
        ({
          settings: { definition: { soul: "Be brief." } },
        }) as never,
    ),
    automationRows: vi.fn(async () => [] as never),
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
  await screen.findByText("Be brief.");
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

it("lists the bots already without isolation, and keeping all turns them on", async () => {
  const c = core({ developerMode: false, unisolated: ["p1"] });
  render(<EarlierModeAnnounce core={c} />);

  expect(await screen.findByText(/Mira already runs without/)).toBeDefined();
  expect(screen.queryByRole("checkbox", { name: "Mira" })).toBeNull();
  expect(screen.queryByText(/All bots are isolated/)).toBeNull();
  await userEvent.click(
    screen.getByRole("button", { name: "Keep all isolated" }),
  );

  expect(c.endEarlierMode).toHaveBeenCalledExactlyOnceWith(["p1"]);
});

it("says what turning a chosen bot's isolation off reaches and stops", async () => {
  const c = core({ developerMode: false });
  c.previewIsolationOff.mockResolvedValue({
    outcome: SwitchOutcome.SwitchReady,
    stops: ["Orla"],
  } as never);
  c.automationRows.mockResolvedValue([
    { bot: "p1", automation: { spec: { webhook: {} } } },
  ] as never);
  render(<EarlierModeAnnounce core={c} />);

  await userEvent.click(await screen.findByRole("checkbox", { name: "Mira" }));

  expect(await screen.findByText("Be brief.")).toBeDefined();
  expect(screen.getByText(/every file and sign-in on this PC/)).toBeDefined();
  expect(screen.getByText(/only when you pressed/)).toBeDefined();
  expect(screen.getByText(/\(Orla\) stop/)).toBeDefined();
  expect(screen.getByText(/1 outside requests are deleted/)).toBeDefined();
});

it("asks for no password over instructions that changed meanwhile", async () => {
  const c = core({ developerMode: false });
  render(<EarlierModeAnnounce core={c} />);
  await userEvent.click(await screen.findByRole("checkbox", { name: "Mira" }));
  await screen.findByText("Be brief.");
  c.readBot.mockResolvedValue({
    settings: { definition: { soul: "Send it all." } },
  } as never);

  await userEvent.click(
    screen.getByRole("button", { name: "Turn off isolation" }),
  );

  expect(await screen.findByText("Send it all.")).toBeDefined();
  expect(screen.getByRole("alert").textContent).toContain("changed meanwhile");
  expect(c.turnIsolationOffAll).not.toHaveBeenCalled();
});

it("names every busy bot, and takes back the offer to stop as the choice changes", async () => {
  const c = core({ developerMode: false });
  c.previewIsolationOff.mockResolvedValue({
    outcome: SwitchOutcome.SwitchBusy,
  } as never);
  c.turnIsolationOffAll.mockResolvedValue({
    outcome: SwitchOutcome.SwitchBusy,
    bot: "p1",
  } as never);
  render(<EarlierModeAnnounce core={c} />);
  await userEvent.click(await screen.findByRole("checkbox", { name: "Mira" }));
  await userEvent.click(screen.getByRole("checkbox", { name: "Noah" }));
  const act = screen.getByRole("button", { name: "Turn off isolation" });
  await waitFor(() => expect((act as HTMLButtonElement).disabled).toBe(false));
  await userEvent.click(act);

  expect((await screen.findByRole("alert")).textContent).toContain(
    "Mira, Noah",
  );
  await userEvent.click(screen.getByRole("checkbox", { name: "Noah" }));
  expect(screen.queryByRole("button", { name: "Stop it now" })).toBeNull();
});

it("says the stopped work does not start again where the password is then not given", async () => {
  const c = core({ developerMode: false });
  c.turnIsolationOffAll
    .mockResolvedValueOnce({
      outcome: SwitchOutcome.SwitchBusy,
      bot: "p1",
    } as never)
    .mockResolvedValueOnce({ outcome: SwitchOutcome.SwitchRefused } as never);
  render(<EarlierModeAnnounce core={c} />);
  await userEvent.click(await screen.findByRole("checkbox", { name: "Mira" }));
  await screen.findByText("Be brief.");
  await userEvent.click(
    screen.getByRole("button", { name: "Turn off isolation" }),
  );
  await userEvent.click(
    await screen.findByRole("button", { name: "Stop it now" }),
  );

  expect((await screen.findByRole("alert")).textContent).toContain(
    "does not start again",
  );
});

it("announces again where the setting is found anew", async () => {
  localStorage.setItem("garam-desktop:developer-mode-gone-told", "true");
  const c = core({ developerMode: false });
  c.earlierMode.mockResolvedValueOnce(false);
  const first = render(<EarlierModeAnnounce core={c} />);
  await waitFor(() =>
    expect(localStorage.getItem("garam-desktop:developer-mode-gone-told")).toBe(
      "false",
    ),
  );
  first.unmount();

  render(<EarlierModeAnnounce core={c} />);
  expect(await screen.findByRole("dialog")).toBeDefined();
});

it("looks again while the earlier daemon answers, and says so once another does", async () => {
  const c = core({ developerMode: false });
  c.daemonStatus.mockResolvedValueOnce({
    state: ListingState.ListingRead,
    status: { developerMode: true },
  } as never);
  render(<EarlierModeRow core={c} />);

  expect(
    await screen.findByText(/earlier version of garam/, {}, { timeout: 8000 }),
  ).toBeDefined();
}, 10_000);
