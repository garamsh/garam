import { Toaster } from "@garam/design/ui/toast";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { Advanced } from "./Advanced";
import { stubCore } from "./stubCore";
import { PackageReason } from "./hub";
import type { PreparedUpdate, Update } from "./hub";
import { UpdateNotice } from "./UpdateNotice";
import { UpdatesProvider } from "./updates";

const update = (over: Partial<Update> = {}): Update => ({
  current: "0.1.0",
  latest: "0.1.1",
  available: true,
  downloadUrl: "https://garam.sh/download",
  viaSystem: false,
  inApp: false,
  currentDate: "2026-11-02T00:00:00Z",
  ...over,
});

const ready = (over: Partial<PreparedUpdate> = {}): PreparedUpdate => ({
  version: "0.1.1",
  date: "2026-12-26T12:00:00Z",
  urgent: "",
  turnedOn: false,
  package: PackageReason.$zero,
  ...over,
});

const core = (
  answer: () => Promise<Update>,
  prepare: () => Promise<PreparedUpdate> = async () => ready(),
) => ({
  ...stubCore(),
  checkUpdate: vi.fn(answer),
  prepareUpdate: vi.fn(prepare),
  turnOnUpdate: vi.fn(async (_version: string) => {}),
  wentBackFrom: vi.fn(async () => ""),
  tryUpdateAgain: vi.fn(async (_version: string) => {}),
  openLink: vi.fn(),
});

type TestCore = ReturnType<typeof core>;

// the app's one check, shared by the bar and Advanced
const withCheck = (c: TestCore, ...children: ReactNode[]) => (
  <Toaster label="Notifications" closeLabel="Dismiss">
    <UpdatesProvider core={c}>{children}</UpdatesProvider>
  </Toaster>
);

beforeEach(() => localStorage.clear());
afterEach(cleanup);

it("tells a newer version is out, opens garam.sh and says how to verify", async () => {
  const c = core(async () => update());
  render(withCheck(c, <Advanced core={c} />));
  expect(
    await screen.findByText("garam 0.1.1 is available. You have 0.1.0."),
  ).toBeDefined();
  expect(
    screen.getByText(/key fingerprint shown on the download page/),
  ).toBeDefined();
  fireEvent.click(
    screen.getByRole("button", { name: "Download from garam.sh" }),
  );
  expect(c.openLink).toHaveBeenCalledWith("https://garam.sh/download");
});

it("says the app is current, and checks again on request", async () => {
  const c = core(async () => update({ available: false, latest: "0.1.0" }));
  render(withCheck(c, <Advanced core={c} />));
  expect(
    await screen.findByText("garam 0.1.0 is the newest version."),
  ).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Check now" }));
  await waitFor(() => expect(c.checkUpdate).toHaveBeenCalledTimes(2));
});

it("says a development build asks nothing", async () => {
  const c = core(async () =>
    update({ current: "", available: false, latest: "" }),
  );
  render(withCheck(c, <Advanced core={c} />));
  expect(await screen.findByText(/development build/)).toBeDefined();
});

it("reports a check that failed", async () => {
  const c = core(async () => {
    throw new Error("garam.sh answered 503");
  });
  render(withCheck(c, <Advanced core={c} />));
  expect((await screen.findByRole("alert")).textContent).toContain(
    "garam.sh answered 503",
  );
});

it("asks nothing once the check is turned off, and keeps it off", async () => {
  const c = core(async () => update());
  const { unmount } = render(withCheck(c, <Advanced core={c} />));
  await screen.findByText(/is available/);
  fireEvent.click(
    screen.getByRole("checkbox", { name: "Check garam.sh for a new version" }),
  );
  expect(screen.queryByText(/is available/)).toBeNull();
  const calls = c.checkUpdate.mock.calls.length;
  unmount();
  const again = core(async () => update());
  render(withCheck(again, <UpdateNotice core={again} />));
  expect(screen.queryByRole("status")).toBeNull();
  expect(again.checkUpdate).not.toHaveBeenCalled();
  expect(calls).toBe(1);
});

it("shows a notice for a new version and lets the person put it off", async () => {
  const c = core(async () => update());
  render(withCheck(c, <UpdateNotice core={c} />));
  expect(await screen.findByText("New version 0.1.1")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Download" }));
  expect(c.openLink).toHaveBeenCalledWith("https://garam.sh/download");
  fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));
  expect(screen.queryByText("New version 0.1.1")).toBeNull();
});

it("sends one request for the bar and Advanced together, and turning it off reaches both", async () => {
  const c = core(async () => update());
  render(withCheck(c, <UpdateNotice core={c} />, <Advanced core={c} />));
  expect(await screen.findByText("New version 0.1.1")).toBeDefined();
  expect(
    screen.getByText("garam 0.1.1 is available. You have 0.1.0."),
  ).toBeDefined();
  expect(c.checkUpdate).toHaveBeenCalledTimes(1);
  fireEvent.click(
    screen.getByRole("checkbox", { name: "Check garam.sh for a new version" }),
  );
  expect(screen.queryByText("New version 0.1.1")).toBeNull();
});

// The check has finished once its promise has settled and the screen has
// taken the answer; only then is a silent bar a result and not a wait.
const settled = async (c: TestCore) => {
  await waitFor(() => expect(c.checkUpdate).toHaveBeenCalledTimes(1));
  await act(async () => {
    await c.checkUpdate.mock.results[0]?.value.catch(() => undefined);
  });
};

it("says nothing when no newer version exists", async () => {
  const c = core(async () => update({ available: false }));
  render(withCheck(c, <UpdateNotice core={c} />));
  await settled(c);
  expect(screen.queryByRole("status")).toBeNull();
});

it("says nothing when the check fails", async () => {
  const c = core(async () => {
    throw new Error("down");
  });
  render(withCheck(c, <UpdateNotice core={c} />));
  await settled(c);
  expect(screen.queryByRole("status")).toBeNull();
  expect(screen.queryByRole("alert")).toBeNull();
});

it("says to take a repository's update through the system update and offers no download", async () => {
  const c = core(async () => update({ viaSystem: true }));
  render(withCheck(c, <UpdateNotice core={c} />, <Advanced core={c} />));
  await screen.findByText("New version 0.1.1");
  expect(
    screen.getAllByText("Get it through your system update."),
  ).toHaveLength(2);
  expect(screen.queryByRole("button", { name: "Download" })).toBeNull();
  expect(
    screen.queryByText(/key fingerprint shown on the download page/),
  ).toBeNull();
});

const both = (c: TestCore) =>
  render(withCheck(c, <UpdateNotice core={c} />, <Advanced core={c} />));

it("says nothing of a version it brings until it is ready, and turns it on at a press", async () => {
  let done = (_: PreparedUpdate) => {};
  const c = core(
    async () => update({ inApp: true, viaSystem: true }),
    () => new Promise((resolve) => (done = resolve)),
  );
  both(c);
  expect(await screen.findByText("Downloading and checking it…")).toBeDefined();
  expect(screen.queryByText("New version 0.1.1")).toBeNull();

  await act(async () => done(ready({ urgent: "a hole" })));
  expect(screen.getByText("New version 0.1.1")).toBeDefined();
  expect(
    screen.getByText(
      "Please don’t wait with this one: a hole Signed on Dec 26, 2026.",
    ),
  ).toBeDefined();
  expect(
    screen.getByText("You have 0.1.0, signed on Nov 2, 2026."),
  ).toBeDefined();
  // The system update goes on beside it and is not what is asked for.
  expect(screen.queryByText("Get it through your system update.")).toBeNull();
  expect(c.turnOnUpdate).not.toHaveBeenCalled();

  fireEvent.click(screen.getAllByRole("button", { name: "Update" })[0]!);
  expect(
    await screen.findByText(/The app opens as this version the next time/),
  ).toBeDefined();
  expect(c.turnOnUpdate).toHaveBeenCalledExactlyOnceWith("0.1.1");
  expect(screen.queryByRole("button", { name: "Update" })).toBeNull();
});

it("offers the version that was brought where the newest needs one between", async () => {
  const c = core(async () => update({ inApp: true, latest: "0.3.0" }));
  both(c);
  expect(await screen.findByText("New version 0.1.1")).toBeDefined();
});

it("says no more of a version turned on before", async () => {
  const c = core(
    async () => update({ inApp: true }),
    async () => ready({ turnedOn: true }),
  );
  both(c);
  expect(
    await screen.findByText(/The app opens as this version the next time/),
  ).toBeDefined();
  expect(screen.queryByText("New version 0.1.1")).toBeNull();
});

it("offers the package and says why where the app cannot bring the version", async () => {
  const c = core(
    async () => update({ inApp: true }),
    async () => ready({ package: PackageReason.PackageRuns }),
  );
  both(c);
  expect(await screen.findByText("New version 0.1.1")).toBeDefined();
  expect(
    screen.getAllByText(/doesn’t let programs run from your home folder/),
  ).toHaveLength(2);
  fireEvent.click(screen.getByRole("button", { name: "Download" }));
  expect(c.openLink).toHaveBeenCalledWith("https://garam.sh/download");
});

it("keeps a download that failed to Settings", async () => {
  const c = core(
    async () => update({ inApp: true }),
    async () => {
      throw new Error("no room");
    },
  );
  both(c);
  expect((await screen.findByRole("alert")).textContent).toContain("no room");
  expect(screen.queryByText("New version 0.1.1")).toBeNull();
});

it("says why a press did not work, and lets it be pressed again", async () => {
  const c = core(async () => update({ inApp: true }));
  c.turnOnUpdate.mockRejectedValueOnce(new Error("it was undone"));
  render(withCheck(c, <UpdateNotice core={c} />));
  fireEvent.click(await screen.findByRole("button", { name: "Update" }));
  expect(await screen.findByText(/it was undone/)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Update" }));
  expect(
    await screen.findByText("The app opens as this version the next time."),
  ).toBeDefined();
});

it("offers none where every newer one was undone here", async () => {
  const c = core(
    async () => update({ inApp: true }),
    async () => ready({ version: "" }),
  );
  both(c);
  expect(await screen.findByText(/isn’t offered again/)).toBeDefined();
  expect(screen.queryByText("New version 0.1.1")).toBeNull();
  expect(screen.queryByRole("button", { name: /Download/ })).toBeNull();
});

const failedHere =
  "Version 0.1.1 didn’t start, so you’re on the version before it.";

it("says that a version did not start, and tries it again at a press", async () => {
  // The person lets the app look for no update, which this is not.
  localStorage.setItem("check-updates", "false");
  const c = core(async () => update());
  c.wentBackFrom.mockResolvedValue("0.1.1");
  c.tryUpdateAgain.mockRejectedValueOnce(new Error("the disk is full"));
  render(withCheck(c, <UpdateNotice core={c} />));
  expect(await screen.findByText(failedHere)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(await screen.findByText(/the disk is full/)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(
    await screen.findByText("The app opens as this version the next time."),
  ).toBeDefined();
  expect(c.tryUpdateAgain).toHaveBeenLastCalledWith("0.1.1");
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));
  expect(screen.queryByText(failedHere)).toBeNull();
});

it("keeps trying again in Settings once the notice is closed", async () => {
  const c = core(async () => update({ available: false }));
  c.wentBackFrom.mockResolvedValue("0.1.1");
  both(c);
  expect(await screen.findAllByText(failedHere)).toHaveLength(2);
  fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  await waitFor(() => expect(c.tryUpdateAgain).toHaveBeenCalledWith("0.1.1"));
});

it("tells once that a version did not start, and again where it fails again", async () => {
  const c = core(async () => update({ available: false }));
  c.wentBackFrom.mockResolvedValue("0.1.1");
  both(c);
  expect(await screen.findAllByText(failedHere)).toHaveLength(2);
  fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));
  cleanup();
  both(c);
  expect(await screen.findAllByText(failedHere)).toHaveLength(1);
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  await screen.findByText(/The app opens as this version the next time/);
  expect(screen.queryByRole("button", { name: "Dismiss" })).toBeNull();
  cleanup();
  both(c);
  expect(await screen.findAllByText(failedHere)).toHaveLength(2);
  fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));
  cleanup();
  c.wentBackFrom.mockResolvedValue("0.1.2");
  both(c);
  expect(await screen.findAllByText(/Version 0.1.2 didn’t start/)).toHaveLength(
    2,
  );
});

it("does not offer the version that did not start as a new one", async () => {
  const c = core(async () => update({ viaSystem: true }));
  c.wentBackFrom.mockResolvedValue("0.1.1");
  render(withCheck(c, <UpdateNotice core={c} />));
  expect(await screen.findByText(failedHere)).toBeDefined();
  await settled(c);
  expect(screen.queryByText("New version 0.1.1")).toBeNull();
});
