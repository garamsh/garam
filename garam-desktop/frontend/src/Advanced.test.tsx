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
import type { Update } from "./hub";
import { UpdateNotice } from "./UpdateNotice";
import { UpdatesProvider } from "./updates";

const update = (over: Partial<Update> = {}): Update => ({
  current: "0.1.0",
  latest: "0.1.1",
  available: true,
  downloadUrl: "https://garam.sh/download",
  viaSystem: false,
  ...over,
});

const core = (answer: () => Promise<Update>) => ({
  ...stubCore(),
  checkUpdate: vi.fn(answer),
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
