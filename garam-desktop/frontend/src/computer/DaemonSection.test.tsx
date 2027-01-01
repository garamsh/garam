import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";

import { DaemonSection } from "./DaemonSection";
import {
  type DaemonStatus,
  ListingState,
  StartOutcome,
  SwitchOutcome,
} from "../core/place";
import { HelpOpener } from "../lib/help";

afterEach(cleanup);

const answer = (over: Partial<DaemonStatus> = {}): DaemonStatus => ({
  state: ListingState.ListingRead,
  status: {
    version: "0.1.0",
    kind: "pc",
    developerModeKnown: true,
    developerMode: false,
    behind: [],
    providers: [
      { name: "host-sandbox", ready: true },
      {
        name: "container",
        ready: false,
        message: "no container engine answers",
      },
    ],
  },
  detail: "",
  user: "",
  daemonOlder: false,
  ...over,
});

const core = (status: () => Promise<DaemonStatus>) => ({
  daemonStatus: vi.fn(status),
  participants: vi.fn(async () => [
    { id: "jin", kind: "bot", name: "Jin" } as never,
  ]),
  startService: vi.fn(async () => ({
    outcome: StartOutcome.Started,
    detail: "",
  })),
  setBotsMemory: vi.fn(async () => {}),
  earlierMode: vi.fn(async () => false),
  endEarlierMode: vi.fn(async () => ({ outcome: SwitchOutcome.Switched })),
  previewIsolationOff: vi.fn(async () => ({
    outcome: SwitchOutcome.SwitchReady,
  })),
  readBot: vi.fn(async () => ({}) as never),
  automationRows: vi.fn(async () => [] as never),
  turnIsolationOffAll: vi.fn(async () => ({
    outcome: SwitchOutcome.Switched,
  })),
  listBots: vi.fn(async () => ({}) as never),
});

it("names the bots that still work on the version before", async () => {
  const status = answer();
  status.status.behind = ["jin"];
  const { unmount } = render(<DaemonSection core={core(async () => status)} />);
  expect(
    await screen.findByText(
      "Still working on the version before: Jin. Once the new version has proved to run, each moves after the task it is on.",
    ),
  ).toBeDefined();
  unmount();

  render(<DaemonSection core={core(async () => answer())} />);
  await screen.findByText("Version 0.1.0");
  expect(screen.queryByText(/Still working/)).toBeNull();
});

it("shows the daemon's release and how each provider stands", async () => {
  render(<DaemonSection core={core(async () => answer())} />);

  expect(await screen.findByText("Version 0.1.0")).toBeDefined();
  expect(screen.getByText("host-sandbox: ready")).toBeDefined();
  expect(
    screen.getByText("container: not ready (no container engine answers)"),
  ).toBeDefined();
});

it("does not print an empty reason for a provider that gave none", async () => {
  const status = answer({
    status: {
      version: "0.1.0",
      kind: "pc",
      providers: [{ name: "container", ready: false }],
      developerModeKnown: true,
      developerMode: false,
    },
  });
  render(<DaemonSection core={core(async () => status)} />);

  expect(await screen.findByText("container: not ready")).toBeDefined();
});

it("says nothing of providers where the service links none", async () => {
  const status = answer({
    status: {
      version: "0.1.0",
      kind: "pc",
      providers: [],
      developerModeKnown: true,
      developerMode: false,
    },
  });
  render(<DaemonSection core={core(async () => status)} />);

  const version = await screen.findByText("Version 0.1.0");
  expect(version.parentElement?.children).toHaveLength(1);
});

it("shows starting, not down, while a started daemon opens its socket", async () => {
  const down = answer({ state: ListingState.ListingDown, detail: "x" });
  const c = core(async () => down);
  render(<DaemonSection core={c} />);
  fireEvent.click(
    await screen.findByRole("button", { name: "Start the service" }),
  );
  c.daemonStatus.mockImplementation(async () => answer());

  expect(await screen.findByText("Starting…")).toBeDefined();
  expect(
    screen.queryByRole("button", { name: "Start the service" }),
  ).toBeNull();
  expect(
    await screen.findByText(/Version 0.1.0/, {}, { timeout: 3000 }),
  ).toBeDefined();
});

it("offers starting a daemon that is down, and reads it again once it started", async () => {
  const down = answer({ state: ListingState.ListingDown, detail: "no socket" });
  const c = core(async () => down);
  render(<DaemonSection core={c} />);
  // The core's detail is not a reason the person acts on.
  expect(
    await screen.findByText("The garam bot service on this PC isn’t running."),
  ).toBeDefined();
  expect(screen.queryByText(/no socket/)).toBeNull();

  c.daemonStatus.mockImplementation(async () => answer());
  fireEvent.click(screen.getByRole("button", { name: "Start the service" }));

  expect(await screen.findByText("Version 0.1.0")).toBeDefined();
  expect(c.startService).toHaveBeenCalledOnce();
});

it("says why a start did not happen", async () => {
  const c = core(async () =>
    answer({ state: ListingState.ListingDown, detail: "x" }),
  );
  c.startService.mockImplementation(async () => ({
    outcome: StartOutcome.Refused,
    detail: "",
  }));
  render(<DaemonSection core={c} />);

  fireEvent.click(
    await screen.findByRole("button", { name: "Start the service" }),
  );

  expect(
    await screen.findByText(
      "Couldn’t start the service: The password was not accepted.",
    ),
  ).toBeDefined();
});

it("says once that the service did not start, with why", async () => {
  const c = core(async () =>
    answer({ state: ListingState.ListingDown, detail: "x" }),
  );
  c.startService.mockImplementation(async () => ({
    outcome: StartOutcome.StartFailed,
    detail: "Unit file is masked.",
  }));
  render(<DaemonSection core={c} />);

  fireEvent.click(
    await screen.findByRole("button", { name: "Start the service" }),
  );

  expect(
    await screen.findByText("Couldn’t start the service: Unit file is masked."),
  ).toBeDefined();
});

it("names the account the daemon does not admit and which side is older", async () => {
  const c = core(async () =>
    answer({ state: ListingState.ListingNotAdmitted, user: "sam" }),
  );
  render(<DaemonSection core={c} />);
  expect(await screen.findByText(/sam can’t use the service/)).toBeDefined();

  c.daemonStatus.mockImplementation(async () =>
    answer({ state: ListingState.ListingUnsupported, daemonOlder: true }),
  );
  fireEvent.click(screen.getByRole("button", { name: "Read again" }));
  await waitFor(() =>
    expect(
      screen.getByText(/The service is older than this app/),
    ).toBeDefined(),
  );
});

it("says so when the core could not read the daemon", async () => {
  render(
    <DaemonSection
      core={core(async () => {
        throw new Error("boom");
      })}
    />,
  );

  expect(
    await screen.findByText(/Couldn’t read the service: .*boom/),
  ).toBeDefined();
});

it("offers help beside a start that did not happen", async () => {
  const open = vi.fn();
  const c = core(async () =>
    answer({ state: ListingState.ListingDown, detail: "x" }),
  );
  c.startService.mockImplementation(async () => ({
    outcome: StartOutcome.Refused,
    detail: "",
  }));
  render(
    <HelpOpener.Provider value={open}>
      <DaemonSection core={c} />
    </HelpOpener.Provider>,
  );

  fireEvent.click(
    await screen.findByRole("button", { name: "Start the service" }),
  );
  fireEvent.click(await screen.findByRole("button", { name: "Get help" }));

  expect(open).toHaveBeenCalledWith("contact");
});
