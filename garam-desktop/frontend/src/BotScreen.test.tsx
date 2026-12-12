import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Origin } from "../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { App } from "./App";
import { BotScreen } from "./BotScreen";
import { LanguageProvider } from "./i18n";
import { stubAccount } from "./stubAccount";
import { stubLogin } from "./stubLogin";
import { stubSettings } from "./stubSettings";
import { stubHub } from "./stubHub";
import { stubWorkspace } from "./workspaceKind";
import { stubCluster } from "./stubCluster";
import { stubOrganization } from "./stubOrganization";
import {
  AdmitOutcome,
  DeveloperOutcome,
  type Bot,
  type Core,
  Fault,
  ListingState,
  StartOutcome,
  StopMode,
} from "./place";

// jsdom implements neither, and the menu calls both while opening.
Element.prototype.hasPointerCapture = () => false;
Element.prototype.scrollIntoView = () => {};

afterEach(cleanup);

const AT = "2026-12-05T14:02:00";

const busy: Bot = {
  name: "reviewer",
  owner: "",
  origin: Origin.OriginFile,
  revision: "",
  role: "Reviews pull requests",
  stopped: false,
  stopping: false,
  available: { status: "True", reason: "Available", since: AT },
  fault: Fault.NoFault,
  activity: {
    current: { summary: "Reviewing PR #412", startedAt: AT },
    finished: [
      {
        summary: "Approved PR #409",
        finishedAt: "2026-12-05T13:40:00",
        outcome: "done",
        links: [{ url: "https://example.test/409", title: "PR #409" }],
      },
      {
        summary: "Ran the tests",
        finishedAt: "2026-12-05T11:12:00",
        outcome: "failed",
      },
    ],
  },
};

const stopped: Bot = {
  ...busy,
  stopped: true,
  activity: { finished: [] },
  available: { status: "False", reason: "Stopped", since: AT },
};

// A core holding one Bot, whose stop and start change it as the
// daemon's do. tooOld answers as a 0.1 daemon does.
function fake(first: Bot, { tooOld = false, pending = false } = {}) {
  let bot = first;
  let waiting = pending;
  const core = {
    ...stubAccount,
    ...stubLogin,
    ...stubSettings,
    ...stubHub,
    ...stubWorkspace,
    ...stubOrganization,
    ...stubCluster,
    listBots: vi.fn(async () => ({
      state: ListingState.ListingRead,
      bots: [bot],
      detail: "",
      user: "",
      daemonOlder: false,
    })),
    daemonStatus: async () => ({
      state: ListingState.ListingRead,
      status: {
        version: "0.1.0",
        kind: "pc",
        providers: [],
        developerModeKnown: true,
        developerMode: false,
      },
      detail: "",
      user: "",
      daemonOlder: false,
    }),
    startService: vi.fn(async () => ({
      outcome: StartOutcome.Started,
      detail: "",
    })),
    admit: vi.fn(async () => ({ outcome: AdmitOutcome.Admitted, detail: "" })),
    setDeveloperMode: async () => ({
      outcome: DeveloperOutcome.DeveloperChanged,
      detail: "",
    }),
    onOpenBot: () => () => {},
    onAccessNotice: () => () => {},
    onRegistrationEnded: () => () => {},
    accessTrouble: async () => [],
    onOpenChat: () => () => {},
    onOpenItem: () => () => {},
    copy: vi.fn(async () => {}),
    stop: vi.fn(async (_: string, mode: StopMode) => {
      if (tooOld && mode === StopMode.StopAfterCurrent) {
        return { afterCurrentUnsupported: true };
      }
      bot =
        mode === StopMode.StopNow
          ? stopped
          : { ...bot, stopping: true, stopped: false };
      return { afterCurrentUnsupported: false };
    }),
    start: vi.fn(async () => {
      bot = busy;
    }),
    restart: vi.fn(async () => {}),
    changePending: vi.fn(async () => waiting),
    cancelChange: vi.fn(async () => {
      waiting = false;
      bot = busy;
    }),
    openLink: vi.fn(),
  } satisfies Core;
  return core;
}

async function openBot(core: Core) {
  render(<App core={core} />);
  fireEvent.click(screen.getByRole("button", { name: "Bots" }));
  fireEvent.click(await screen.findByRole("button", { name: /^reviewer/ }));
}

function choose(item: string) {
  fireEvent.keyDown(screen.getByRole("button", { name: "Actions" }), {
    key: "Enter",
  });
  fireEvent.click(screen.getByRole("menuitem", { name: item }));
}

const press = (name: string) =>
  act(async () => {
    fireEvent.click(screen.getByRole("button", { name }));
  });

const row = () => screen.getByRole("navigation", { name: "Bots" }).textContent;

test("shows the task in hand and the finished ones with outcomes", async () => {
  const core = fake(busy);
  await openBot(core);

  expect(screen.getByRole("region", { name: "Now" }).textContent).toContain(
    "Working",
  );
  const today = within(screen.getByRole("list", { name: "Today" }))
    .getAllByRole("listitem")
    .map((item) => item.textContent);
  expect(today).toEqual([
    "14:02Reviewing PR #412now",
    "13:40Approved PR #409Done",
    "11:12Ran the testsFailed",
  ]);
  fireEvent.click(screen.getByRole("link", { name: "PR #409" }));
  expect(core.openLink).toHaveBeenCalledWith("https://example.test/409");
});

test("links the words a title already says, and appends only others", async () => {
  const link = (title: string, n: string) => ({
    url: `https://example.test/${n}`,
    title,
  });
  const task = (summary: string, links: ReturnType<typeof link>[]) => ({
    summary,
    links,
    finishedAt: AT,
    outcome: "done" as const,
  });
  await openBot(
    fake({
      ...busy,
      activity: {
        finished: [
          task("Merged pr #409 and closed #41", [
            link("PR #409", "409"),
            link("#41", "41"),
          ]),
          task("Closed PR #409", [link("PR #40", "40")]),
          task("Wrote notes", [link("Wrote notes", "notes")]),
        ],
      },
    }),
  );

  const links = within(screen.getByRole("list", { name: "Today" }))
    .getAllByRole("link")
    .map((a) => a.textContent);
  expect(links).toEqual(["pr #409", "#41", "PR #40", "Wrote notes"]);
  const today = within(screen.getByRole("list", { name: "Today" }))
    .getAllByRole("listitem")
    .map((item) => item.textContent);
  expect(today).toEqual([
    "14:02Merged pr #409 and closed #41Done",
    "14:02Closed PR #409PR #40Done",
    "14:02Wrote notesDone",
  ]);
});

test("shows the bot's engine", async () => {
  await openBot(fake(busy));

  expect(
    (await screen.findByRole<HTMLSelectElement>("combobox", { name: "Engine" }))
      .value,
  ).toBe("claude-code");
});

test("offers pause before restart, with no note", async () => {
  await openBot(fake(busy));

  fireEvent.keyDown(screen.getByRole("button", { name: "Actions" }), {
    key: "Enter",
  });

  expect(screen.getByRole("menu").textContent).toBe("Pause…Restart…");
});

test("pauses after the task by default, and undoes it", async () => {
  const core = fake(busy);
  await openBot(core);
  choose("Pause…");

  expect(document.activeElement?.textContent).toBe("Cancel");
  expect(core.stop).not.toHaveBeenCalled();
  await press("Pause after this task");

  expect(core.stop).toHaveBeenCalledWith("reviewer", "after-current");
  expect(screen.getByRole("status").textContent).toBe(
    "reviewer will pause after this taskUndo",
  );
  expect(row()).toContain("Pausing");

  await press("Undo");

  expect(core.start).toHaveBeenCalledWith("reviewer");
  expect(screen.queryByRole("status")).toBeNull();
  expect(row()).toContain("Working");
});

test("says a change waits only while one is pending, and offers to cancel it", async () => {
  const core = fake({ ...busy, stopping: true }, { pending: true });
  await openBot(core);

  expect(await screen.findByText(/waits for this task to end/)).toBeTruthy();
  await press("Cancel the change");

  expect(core.cancelChange).toHaveBeenCalledWith("reviewer");
  expect(core.stop).not.toHaveBeenCalled();
  expect(screen.queryByText(/waits for this task to end/)).toBeNull();
  expect(
    screen.queryByRole("button", { name: "Cancel the change" }),
  ).toBeNull();
  expect(row()).toContain("Working");
});

test("says nothing of a change for a pause nobody's change waits on", async () => {
  await openBot(fake({ ...busy, stopping: true }));

  await screen.findByRole("button", { name: "Stop the task now…" });
  expect(screen.queryByText(/waits for this task to end/)).toBeNull();
  expect(
    screen.queryByRole("button", { name: "Cancel the change" }),
  ).toBeNull();
});

test("shows where cancelling the change failed", async () => {
  const core = fake({ ...busy, stopping: true }, { pending: true });
  core.cancelChange.mockRejectedValueOnce(
    new Error("the bot has no change waiting"),
  );
  await openBot(core);

  await screen.findByText(/waits for this task to end/);
  await press("Cancel the change");

  expect(screen.getByRole("alert").textContent).toContain("no change waiting");
});

test("offers to stop a task that a pause or a change waits for", async () => {
  const core = fake({ ...busy, stopping: true }, { pending: true });
  await openBot(core);

  expect(await screen.findByText(/waits for this task to end/)).toBeTruthy();
  await press("Stop the task now…");
  expect(core.stop).not.toHaveBeenCalled();
  await press("Pause now");

  expect(core.stop).toHaveBeenCalledWith("reviewer", "now");
});

test("pauses now when chosen", async () => {
  const core = fake(busy);
  await openBot(core);
  choose("Pause…");
  fireEvent.click(screen.getByRole("radio", { name: /^Now/ }));
  await press("Pause now");

  expect(core.stop).toHaveBeenCalledWith("reviewer", "now");
  expect(screen.getByRole("status").textContent).toBe("reviewer is pausedUndo");
  expect(row()).toContain("Paused");
});

test("says an old daemon cannot wait, and offers only now", async () => {
  const core = fake(busy, { tooOld: true });
  await openBot(core);
  choose("Pause…");
  await press("Pause after this task");

  expect(screen.getByRole("alert").textContent).toContain(
    "too old to pause after a task",
  );
  const after = screen.getByRole<HTMLInputElement>("radio", {
    name: /^After this task/,
  });
  expect(after.disabled).toBe(true);
  expect(screen.queryByRole("status")).toBeNull();

  await press("Pause now");

  expect(core.stop).toHaveBeenLastCalledWith("reviewer", "now");
});

test("keeps the dialog and says why where a pause fails", async () => {
  const core = fake(busy);
  core.stop.mockRejectedValueOnce(new Error("the daemon cannot be reached"));
  await openBot(core);
  choose("Pause…");
  await press("Pause after this task");

  expect(screen.getByRole("alert").textContent).toBe(
    "the daemon cannot be reached",
  );
  expect(screen.getByRole("alertdialog")).toBeDefined();
});

test("resumes a stopped bot", async () => {
  const core = fake(stopped);
  await openBot(core);
  expect(screen.getByRole("region", { name: "Now" }).textContent).toContain(
    "Pausedsince 14:02",
  );
  expect(screen.getByText("No tasks in the last 24 hours.")).toBeDefined();

  expect(screen.queryByRole("button", { name: "Actions" })).toBeNull();
  await press("Resume");

  expect(core.start).toHaveBeenCalledWith("reviewer");
  expect(screen.getByRole("region", { name: "Now" }).textContent).toContain(
    "Working",
  );
});

test("cancels a pending stop from the bot's screen", async () => {
  const core = fake({ ...busy, stopping: true });
  await openBot(core);

  choose("Don’t pause");
  await act(async () => {});

  expect(core.start).toHaveBeenCalledWith("reviewer");
});

test("restarts only after asking, saying the task starts over", async () => {
  const core = fake(busy);
  await openBot(core);
  choose("Restart…");

  expect(screen.getByRole("alertdialog").textContent).toContain(
    "It starts over",
  );
  expect(core.restart).not.toHaveBeenCalled();
  await press("Restart reviewer");

  expect(core.restart).toHaveBeenCalledWith("reviewer");
  expect(screen.queryByRole("alertdialog")).toBeNull();
});

// Renders the screen in Korean, where the account keeps it.
function inKorean(bot: Bot | undefined, core: Core) {
  const language = {
    language: vi.fn(async () => "ko"),
    setLanguage: vi.fn(async (kept: string) => kept),
  };
  render(
    <LanguageProvider core={language as never}>
      <BotScreen
        name="reviewer"
        bot={bot}
        now={Date.parse("2026-12-05T14:10:00")}
        core={core}
        changed={() => {}}
        paused={() => {}}
      />
    </LanguageProvider>,
  );
}

test("says the state, the day and the outcomes in Korean on 24 hours", async () => {
  inKorean(busy, fake(busy));

  const now = await screen.findByRole("region", { name: "지금" });
  expect(now.textContent).toContain("작업 중");
  expect(now.textContent).toContain("8분");
  expect(screen.getByText("Reviews pull requests · 이 PC")).toBeDefined();
  expect(
    within(screen.getByRole("list", { name: "오늘" }))
      .getAllByRole("listitem")
      .map((item) => item.textContent),
  ).toEqual([
    "14:02Reviewing PR #412진행 중",
    "13:40Approved PR #409완료",
    "11:12Ran the tests실패",
  ]);
  expect(screen.getByRole("button", { name: "동작" })).toBeDefined();
  for (const tab of ["개요", "지침", "커넥터", "자동화"]) {
    expect(screen.getByRole("tab", { name: tab })).toBeDefined();
  }
});

test("says a paused bot's time and Resume in Korean", async () => {
  inKorean(stopped, fake(stopped));

  const now = await screen.findByRole("region", { name: "지금" });
  expect(now.textContent).toContain("일시 중지됨");
  expect(now.textContent).toContain("14:02부터");
  expect(screen.getByRole("button", { name: "다시 시작" })).toBeDefined();
  expect(screen.getByText("지난 24시간 동안 작업이 없습니다.")).toBeDefined();
});

test("says a bot that left the PC in Korean", async () => {
  inKorean(undefined, fake(busy));

  expect(
    await screen.findByText("이 봇은 더 이상 이 PC에 없습니다."),
  ).toBeDefined();
});
