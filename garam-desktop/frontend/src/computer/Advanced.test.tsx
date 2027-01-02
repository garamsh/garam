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
import { LanguageProvider } from "../i18n";
import { PlatformContext } from "../lib/platform";
import { stubCore } from "../testing/stubCore";
import { ListingState } from "../core/place";
import { PackageReason } from "../core/hub";
import type { PreparedUpdate, Update } from "../core/hub";
import { UpdateNotice } from "./UpdateNotice";
import { UpdatesProvider } from "./updates";
import { VersionChange } from "./VersionChange";

const update = (over: Partial<Update> = {}): Update => ({
  current: "0.1.0",
  latest: "0.1.1",
  available: true,
  downloadUrl: "https://garam.sh/download",
  viaSystem: false,
  managed: false,
  inApp: false,
  currentDate: "2026-11-02T00:00:00Z",
  ...over,
});

const ready = (over: Partial<PreparedUpdate> = {}): PreparedUpdate => ({
  version: "0.1.1",
  date: "2026-12-26T12:00:00Z",
  urgent: "",
  turnedOn: false,
  asksPassword: false,
  cutsWork: false,
  package: PackageReason.$zero,
  ...over,
});

const core = (
  answer: () => Promise<Update>,
  prepare: () => Promise<PreparedUpdate> = async () => ready(),
) => ({
  ...stubCore(),
  runningVersion: async () => "0.1.7",
  checkUpdate: vi.fn(answer),
  prepareUpdate: vi.fn(prepare),
  installUpdate: vi.fn(async (_version: string) => {}),
  // The launcher takes a moment, as it does.
  prepareChange: vi.fn(
    (_version: string) => new Promise<void>((done) => setTimeout(done, 10)),
  ),
  stayOnVersion: vi.fn(async () => {}),
  // It answers only where no version came up.
  changeVersion: vi.fn(
    (_version: string, _page: string) => new Promise<void>(() => {}),
  ),
  daemonWentBackFrom: vi.fn(async () => ""),
  tryDaemonAgain: vi.fn(async (_version: string) => {}),
  onDaemonChanged: vi.fn((_changed: () => void) => () => {}),
  wentBackFrom: vi.fn(async () => ""),
  tryUpdateAgain: vi.fn(async (_version: string) => {}),
  openLink: vi.fn(),
});

type TestCore = ReturnType<typeof core>;

// the app's one check, shared by the bar and Advanced
const withCheck = (c: TestCore, ...children: ReactNode[]) => (
  <VersionChange core={c}>
    <Toaster label="Notifications" closeLabel="Dismiss">
      <UpdatesProvider core={c}>{children}</UpdatesProvider>
    </Toaster>
  </VersionChange>
);

beforeEach(() => localStorage.clear());
afterEach(cleanup);

it("tells a newer version is out, opens garam.sh and says how to verify", async () => {
  const c = core(async () => update());
  render(withCheck(c, <Advanced core={c} />));
  expect(await screen.findByText("garam 0.1.1 is available.")).toBeDefined();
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
  expect(await screen.findByText("This is the newest version.")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Check now" }));
  await waitFor(() => expect(c.checkUpdate).toHaveBeenCalledTimes(2));
});

it("says a development build asks nothing", async () => {
  const c = {
    ...core(async () => update({ current: "", available: false, latest: "" })),
    runningVersion: async () => "",
  };
  render(withCheck(c, <Advanced core={c} />));
  expect(await screen.findByText(/development build/)).toBeDefined();
});

it.each([
  [
    "en",
    "update.unreadable",
    /: Couldn’t read the list of releases from garam\.sh\./,
  ],
  [
    "ko",
    "update.unreadable",
    /: garam\.sh에서 릴리스 목록을 읽지 못했습니다\./,
  ],
  // Why is not known, so the core's English is not shown.
  ["en", undefined, /^Couldn’t check for a new version\.$/],
  ["ko", undefined, /^새 버전을 확인하지 못했습니다\.$/],
])("reports in %s a check that failed with %s", async (lang, code, says) => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  const c = core(async () => {
    throw new Error("the daemon is busy", { cause: code && { code } });
  });
  const speaks = { language: async () => lang, setLanguage: async () => lang };
  render(
    <LanguageProvider core={speaks}>
      {withCheck(c, <Advanced core={c} />)}
    </LanguageProvider>,
  );
  await waitFor(() =>
    expect(screen.getByRole("alert").textContent).toMatch(says),
  );
});

it("asks nothing once the check is turned off, and keeps it off", async () => {
  const c = core(async () => update());
  const { unmount } = render(withCheck(c, <Advanced core={c} />));
  await screen.findByText(/is available/);
  fireEvent.click(
    screen.getByRole("switch", { name: "Check garam.sh for a new version" }),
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

it("shows the version that runs with the check turned off, and asks nothing for it", async () => {
  localStorage.setItem("garam-desktop:check-updates", "false");
  const c = core(async () => update());
  render(withCheck(c, <Advanced core={c} />));
  expect(await screen.findByText("Version 0.1.7")).toBeDefined();
  expect(c.checkUpdate).not.toHaveBeenCalled();
});

it("keeps the version beside what a check found", async () => {
  const c = core(async () => update());
  render(withCheck(c, <Advanced core={c} />));
  await screen.findByText("garam 0.1.1 is available.");
  expect(screen.getByText("Version 0.1.7")).toBeDefined();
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
  expect(screen.getByText("garam 0.1.1 is available.")).toBeDefined();
  expect(c.checkUpdate).toHaveBeenCalledTimes(1);
  fireEvent.click(
    screen.getByRole("switch", { name: "Check garam.sh for a new version" }),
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

it("says no more than that an administrator manages the updates", async () => {
  const c = core(async () => update({ managed: true }));
  both(c);
  await screen.findByText("New version 0.1.1");
  expect(
    screen.getAllByText("This PC’s administrator manages its updates."),
  ).toHaveLength(2);
  expect(screen.queryByText("Get it through your system update.")).toBeNull();
  expect(screen.queryByRole("button", { name: /Download/ })).toBeNull();
});

it("says nothing of a version it brings until it is ready, and changes to it at a press", async () => {
  let done = (_: PreparedUpdate) => {};
  const c = core(
    async () => update({ inApp: true, viaSystem: true }),
    () => new Promise((resolve) => (done = resolve)),
  );
  both(c);
  expect(await screen.findByText("Downloading and checking it…")).toBeDefined();
  expect(screen.queryByText("New version 0.1.1")).toBeNull();
  // The screen says so before the effect that asks for the version has
  // run, and until then `done` answers nothing.
  await waitFor(() => expect(c.prepareUpdate).toHaveBeenCalled());

  await act(async () => done(ready({ urgent: "a hole" })));
  expect(screen.getByText("New version 0.1.1")).toBeDefined();
  // Settings says the date too, and the notice only what a press does.
  expect(
    screen.getByText(/ready on this PC\..* Signed on Dec 26, 2026\./),
  ).toBeDefined();
  expect(
    screen.getByText(
      "Please don’t wait with this one: a hole Your bots go on with their work.",
    ),
  ).toBeDefined();
  expect(
    screen.getByText("You have 0.1.0, signed on Nov 2, 2026."),
  ).toBeDefined();
  // The version's own place on the download page says what changed.
  fireEvent.click(screen.getByRole("button", { name: "What changed" }));
  expect(c.openLink).toHaveBeenCalledWith(
    "https://garam.sh/download#release-0.1.1",
  );
  // The system update goes on beside it and is not what is asked for.
  expect(screen.queryByText("Get it through your system update.")).toBeNull();
  expect(c.prepareChange).not.toHaveBeenCalled();

  fireEvent.click(screen.getAllByRole("button", { name: "Update" })[0]!);
  expect(await screen.findByText("Changing to garam 0.1.1…")).toBeDefined();
  expect(c.prepareChange).toHaveBeenCalledExactlyOnceWith("0.1.1");
  await waitFor(() =>
    expect(c.changeVersion).toHaveBeenCalledExactlyOnceWith(
      "0.1.1",
      expect.any(String),
    ),
  );
});

it("offers the version that was brought where the newest needs one between", async () => {
  const c = core(async () => update({ inApp: true, latest: "0.3.0" }));
  both(c);
  expect(await screen.findByText("New version 0.1.1")).toBeDefined();
});

it("offers to change now to a version the next start runs", async () => {
  const c = core(
    async () => update({ inApp: true }),
    async () => ready({ turnedOn: true }),
  );
  render(withCheck(c, <UpdateNotice core={c} />));
  expect(
    await screen.findByText("The app opens as this version the next time."),
  ).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Update" }));
  await waitFor(() => expect(c.changeVersion).toHaveBeenCalled());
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

it("says of a package what becomes of the bots’ work only where that is known", async () => {
  const goesOn = /Your bots go on with their work/;
  const ends = /ends the work your bots have in hand/;
  for (const [cutsWork, says, not] of [
    [true, ends, goesOn],
    [false, goesOn, ends],
  ] as const) {
    both(
      core(
        async () => update({ inApp: true }),
        async () => ready({ package: PackageReason.PackageSystem, cutsWork }),
      ),
    );
    await screen.findByText("New version 0.1.1");
    expect(screen.getByText(says)).toBeDefined();
    expect(screen.queryByText(not)).toBeNull();
    cleanup();
  }
  both(core(async () => update()));
  await screen.findByText("New version 0.1.1");
  screen.getByText("Download the package and install it.");
  expect(screen.queryByText(goesOn)).toBeNull();
  expect(screen.queryByText(ends)).toBeNull();
});

it("tells once why a version could not be brought, and Settings goes on saying so", async () => {
  const c = core(
    async () => update({ inApp: true }),
    async () => {
      throw new Error("the clock is behind");
    },
  );
  both(c);
  expect(await screen.findAllByText(/the clock is behind/)).toHaveLength(2);
  expect(screen.getByText("New version 0.1.1")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));
  cleanup();
  both(c);
  expect(await screen.findAllByText(/the clock is behind/)).toHaveLength(1);
  expect(screen.queryByText("New version 0.1.1")).toBeNull();
});

it("says why a press did not work, and lets it be pressed again", async () => {
  const c = core(async () => update({ inApp: true }));
  c.prepareChange.mockRejectedValueOnce(new Error("it was undone"));
  both(c);
  fireEvent.click(
    (await screen.findAllByRole("button", { name: "Update" }))[0]!,
  );
  expect(await screen.findAllByText(/it was undone/)).toHaveLength(2);
  expect(c.stayOnVersion).toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  await waitFor(() => expect(c.changeVersion).toHaveBeenCalled());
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
  localStorage.setItem("garam-desktop:check-updates", "false");
  const c = core(async () => update());
  c.wentBackFrom.mockResolvedValue("0.1.1");
  c.tryUpdateAgain.mockRejectedValueOnce(new Error("the disk is full"));
  render(withCheck(c, <UpdateNotice core={c} />));
  expect(await screen.findByText(failedHere)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(await screen.findByText(/the disk is full/)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  await waitFor(() =>
    expect(c.changeVersion).toHaveBeenCalledWith("0.1.1", expect.any(String)),
  );
  expect(c.tryUpdateAgain).toHaveBeenLastCalledWith("0.1.1");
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
  await waitFor(() => expect(c.changeVersion).toHaveBeenCalled());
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

it("offers a later version in place of the one that did not start", async () => {
  const c = core(
    async () => update({ inApp: true, latest: "0.1.2" }),
    async () => ready({ version: "0.1.2" }),
  );
  c.wentBackFrom.mockResolvedValue("0.1.1");
  render(withCheck(c, <UpdateNotice core={c} />));
  expect(await screen.findByText("New version 0.1.2")).toBeDefined();
  expect(screen.queryByText(failedHere)).toBeNull();
});

const daemonFailed =
  /service that runs your bots didn’t start as version 0.1.1/;

it("says that the bots' service went back, and starts it again at a press", async () => {
  const c = core(async () => update({ available: false }));
  c.daemonWentBackFrom.mockResolvedValue("0.1.1");
  let changed = () => {};
  c.onDaemonChanged.mockImplementation((told) => {
    changed = told;
    return () => {};
  });
  both(c);
  expect(await screen.findAllByText(daemonFailed)).toHaveLength(2);
  fireEvent.click(screen.getAllByRole("button", { name: "Try again" })[0]!);
  expect(
    await screen.findAllByText(/service is starting as the new version again/),
  ).toHaveLength(2);
  expect(c.tryDaemonAgain).toHaveBeenCalledExactlyOnceWith("0.1.1");
  expect(c.changeVersion).not.toHaveBeenCalled();

  await act(async () => changed());
  expect(
    await screen.findAllByRole("button", { name: "Try again" }),
  ).toHaveLength(2);
  c.daemonWentBackFrom.mockResolvedValue("");
  await act(async () => changed());
  expect(screen.queryByText(daemonFailed)).toBeNull();
});

it("says that a press led to another version", async () => {
  const c = core(async () => update({ available: false }));
  render(
    <VersionChange core={c} missed="0.1.1">
      <Toaster label="Notifications" closeLabel="Dismiss">
        <UpdatesProvider core={c}>
          <UpdateNotice core={c} />
        </UpdatesProvider>
      </Toaster>
    </VersionChange>,
  );
  expect(
    await screen.findByText("garam couldn’t change to version 0.1.1."),
  ).toBeDefined();
});

it("the notice says it where an update ends what a bot has in hand", async () => {
  const c = core(
    async () => update({ inApp: true }),
    async () => ready({ cutsWork: true }),
  );
  render(withCheck(c, <UpdateNotice core={c} />));
  await screen.findByText(
    "Installing it ends the work your bots have in hand.",
  );
  expect(screen.queryByText(/go on with their work/)).toBeNull();
});

it("a version that changes the system says so, and asks before it changes", async () => {
  const c = core(
    async () => update({ inApp: true }),
    async () => ready({ asksPassword: true }),
  );
  c.installUpdate.mockRejectedValueOnce(new Error("nobody typed it"));
  render(withCheck(c, <UpdateNotice core={c} />));
  await screen.findByText(/administrator’s password once/);
  fireEvent.click(screen.getByRole("button", { name: "Update" }));
  await screen.findByText(/nobody typed it/);
  expect(c.prepareChange).not.toHaveBeenCalled();
  // Trying again asks again.
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  await waitFor(() => expect(c.changeVersion).toHaveBeenCalledOnce());
  expect(c.installUpdate.mock.calls).toEqual([["0.1.1"], ["0.1.1"]]);
});

it("reads the folders of deleted bots again once a service started here answers", async () => {
  let up = false;
  const running = stubCore().daemonStatus;
  const c = {
    ...core(async () => update()),
    daemonStatus: async () => {
      const answer = await running();
      return up ? answer : { ...answer, state: ListingState.ListingDown };
    },
    startService: async () => {
      up = true;
      return {} as never;
    },
    leftFolders: async () => {
      if (!up) throw new Error("no socket");
      return [];
    },
  };
  render(withCheck(c, <Advanced core={c} />));
  const unread = /Couldn’t read the folders of deleted bots/;
  expect(await screen.findByText(unread)).toBeTruthy();

  fireEvent.click(
    await screen.findByRole("button", { name: "Start the service" }),
  );

  await waitFor(() => expect(screen.queryByText(unread)).toBeNull());
});

it.each(["darwin", "windows"])(
  "shows only the version that runs on %s",
  async (os) => {
    const c = core(async () => update({ latest: "", available: false }));
    render(
      <PlatformContext.Provider
        value={{ os, botsHere: false, noBots: "notYet" }}
      >
        {withCheck(c, <Advanced core={c} />)}
      </PlatformContext.Provider>,
    );
    expect(await screen.findByText("Version 0.1.7")).toBeTruthy();
    expect(screen.queryByRole("switch", { name: /garam\.sh/ })).toBeNull();
    expect(screen.queryByText(/newest version/)).toBeNull();
  },
);

it("says nothing of the bots' service where bots work apart", async () => {
  const c = core(async () => update({ available: false }));
  c.daemonWentBackFrom.mockResolvedValue("0.1.1");
  render(
    <PlatformContext
      value={{ os: "darwin", botsHere: true, noBots: "", botsApart: true }}
    >
      {withCheck(c, <UpdateNotice core={c} />, <Advanced core={c} />)}
    </PlatformContext>,
  );
  await screen.findAllByText("Version 0.1.7");
  await waitFor(() => expect(c.daemonWentBackFrom).toHaveBeenCalled());
  // The answer is on the screen's state by now.
  await act(async () => {});
  expect(screen.queryByText(daemonFailed)).toBeNull();
});
