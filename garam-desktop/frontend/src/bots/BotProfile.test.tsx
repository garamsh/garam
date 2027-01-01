import { forgetHeld } from "@garam/design/hooks/use-held";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";

import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { App } from "../App";
import { PlatformContext } from "../lib/platform";
import { BotProfile } from "./BotProfile";
import { toMenu, toTeamsList } from "../testing/shellTesting";
import { LanguageProvider } from "../i18n";
import { stubAccount } from "../testing/stubAccount";
import { stubLogin } from "../testing/stubLogin";
import { stubSettings } from "../testing/stubSettings";
import { stubHub } from "../testing/stubHub";
import { stubWorkspace } from "./workspaceKind";
import { organizationsOf, stubOrganization } from "../testing/stubOrganization";
import { stubCowork } from "../testing/stubCowork";
import {
  registrationOf,
  stubRegisteredBots,
} from "../testing/stubRegisteredBots";
import { RegistrationState } from "../core/registeredBots";
import {
  AdmitOutcome,
  type Bot,
  type Core,
  Fault,
  ListingState,
  MemoryState,
  StartOutcome,
  StopMode,
  DeleteStep,
} from "../core/place";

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
  harness: "claude-code",
  model: "",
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
    ...stubCowork,
    ...stubRegisteredBots,
    computers: async () => ({ clusters: [], bots: [] }),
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
    moveSystemState: vi.fn(async () => ({
      outcome: StartOutcome.Started,
      detail: "",
    })),
    startLeavingSystemState: vi.fn(async () => ({
      outcome: StartOutcome.Started,
      detail: "",
    })),
    admit: vi.fn(async () => ({ outcome: AdmitOutcome.Admitted, detail: "" })),
    setBotsMemory: async () => {},
    onOpenBot: () => () => {},
    onWalk: () => () => {},
    onAccessNotice: () => () => {},
    onRegistrationEnded: () => () => {},
    accessTrouble: async () => [],
    onOpenChat: () => () => {},
    onLinkOpened: () => () => {},
    takeLink: async () => null,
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
      return { notReconnected: false };
    }),
    restart: vi.fn(async () => {}),
    deleteBot: vi.fn(async () => deleted()),
    openBotFolders: vi.fn(async () => {}),
    leftFolders: async () => [],
    checkDelete: vi.fn(async () => ({
      tooOld: false,
      trashUnavailable: false,
      mounted: false,
    })),
    leftFolderSize: async () => 0,
    removeLeftFolders: async () => ({
      trashUnavailable: false,
      mounted: false,
    }),
    memory: async () => ({
      state: MemoryState.MemoryRead,
      lines: [],
      files: [],
    }),
    forgetMemory: async () => ({ state: MemoryState.MemoryDone }),
    screenTargets: async () => [],
    takeOver: async () => {},
    handBack: async () => {},
    screenInput: async () => {},
    clearProfile: async () => {},
    screenActivity: async () => [],
    stopScreens: async () => {},
    watchScreen: async () => () => {},
    changePending: vi.fn(async () => waiting),
    cancelChange: vi.fn(async () => {
      waiting = false;
      bot = busy;
    }),
    openLink: vi.fn(),
  } satisfies Core;
  return core;
}

// Where the person was on a page is kept, which no test leaves the
// next.
afterEach(() => forgetHeld());

// What a delete answers, the changes over one that went through.
function deleted(
  changes: Partial<Awaited<ReturnType<Core["deleteBot"]>>> = {},
) {
  return {
    deleted: true,
    afterCurrentUnsupported: false,
    trashUnavailable: false,
    left: DeleteStep.$zero,
    mounted: false,
    kept: { keptBy: "", missing: "", retries: false, botRemoved: false },
    ...changes,
  };
}

// Opens the bot's page from the list of Bots.
async function openBot(core: Core) {
  render(<App core={core} />);
  fireEvent.click(screen.getByRole("button", { name: "My bots" }));
  fireEvent.click(
    within(await screen.findByRole("table")).getByRole("button", {
      name: /^reviewer/,
    }),
  );
}

// Shows one tab of the bot's page; a panel has none.
function tab(name: string) {
  const one = screen.queryByRole("tab", { name: new RegExp(`^${name}`) });
  if (one) fireEvent.mouseDown(one);
}

// From the bot's page to the list it was opened from.
const back = () =>
  fireEvent.click(
    within(screen.getByRole("navigation", { name: "breadcrumb" })).getByRole(
      "button",
      { name: "My bots" },
    ),
  );

// Opens one section of the settings, which a page has on a tab.
async function settings(section: string) {
  tab("Settings");
  fireEvent.click(screen.getByRole("button", { name: section }));
}

// Pauses, restarts or deletes, from the settings of a page; a panel has
// Pause at its top.
async function choose(item: string) {
  if (item === "Pause…") {
    if (screen.queryByRole("tab", { name: "Settings" }))
      await settings("Pause or remove");
    fireEvent.click(screen.getByRole("button", { name: "Pause" }));
    return;
  }
  await settings("Pause or remove");
  fireEvent.click(screen.getByRole("button", { name: item }));
}

const press = (name: string) =>
  act(async () => {
    fireEvent.click(screen.getByRole("button", { name }));
  });

const row = () => {
  if (!screen.queryByRole("tab", { name: "Doing" }))
    return screen.getByRole("table").textContent;
  tab("Doing");
  return screen.getByRole("main").textContent;
};

const chatButton = () =>
  within(screen.getByRole("main")).getByRole("button", { name: "Chat" });

test("shows the task in hand and the finished ones with outcomes", async () => {
  const core = fake(busy);
  await openBot(core);

  expect(row()).toContain("Working");
  const progress = screen.getByRole("region", { name: "In progress" });
  expect(progress.textContent).toContain("Reviewing PR #412");
  const done = within(screen.getByRole("region", { name: "Done" }))
    .getAllByRole("listitem")
    .map((item) => item.textContent);
  expect(done).toEqual(["Approved PR #40913:40", "Ran the testsFailed11:12"]);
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

  const done = within(screen.getByRole("region", { name: "Done" }));
  expect(done.getAllByRole("link").map((a) => a.textContent)).toEqual([
    "pr #409",
    "#41",
    "PR #40",
    "Wrote notes",
  ]);
  expect(done.getAllByRole("listitem").map((item) => item.textContent)).toEqual(
    [
      "Merged pr #409 and closed #4114:02",
      "Closed PR #409PR #4014:02",
      "Wrote notes14:02",
    ],
  );
});

test("shows the bot's engine", async () => {
  await openBot(fake(busy));
  await settings("Engine");

  expect(
    (await screen.findByRole<HTMLSelectElement>("combobox", { name: "Engine" }))
      .value,
  ).toBe("claude-code");
});

test("shows one engine row however often the profile is drawn", async () => {
  const core = fake(busy);
  const drawn = () => (
    <BotProfile
      name="reviewer"
      bot={{ ...busy }}
      now={0}
      core={core}
      changed={() => {}}
      paused={() => {}}
      close={() => {}}
    />
  );
  const { rerender } = render(drawn());
  await settings("Engine");
  await screen.findByRole("combobox", { name: "Engine" });

  // Each drawing is let finish: a row reads its engine before it shows.
  await act(async () => rerender(drawn()));
  await act(async () => rerender(drawn()));

  expect(screen.getAllByRole("combobox", { name: "Engine" })).toHaveLength(1);
});

test("asks the bot to check its tasks from its profile", async () => {
  const core = fake(busy);
  const check = vi.spyOn(core, "checkTasks");
  await openBot(core);

  await userEvent.click(
    screen.getByRole("button", { name: "Check tasks now" }),
  );

  expect(check).toHaveBeenCalledWith(
    "reviewer",
    expect.stringContaining("Look at your tasks"),
  );
});

test("offers pause, restart and delete in the Settings tab", async () => {
  await openBot(fake(busy));

  expect(screen.queryByRole("button", { name: "Pause" })).toBeNull();
  await settings("Pause or remove");

  expect(screen.getByRole("button", { name: "Pause" })).toBeDefined();
  expect(screen.getByRole("button", { name: "Restart…" })).toBeDefined();
  expect(screen.getByRole("button", { name: "Delete…" })).toBeDefined();
});

test("pauses after the task by default, and undoes it", async () => {
  const core = fake(busy);
  await openBot(core);
  await choose("Pause…");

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

test("pauses a registered bot from its organization's Teams, and the shell undoes it", async () => {
  const core = {
    ...fake(busy),
    ...organizationsOf([{ id: "o1", name: "Acme" }], "o1"),
    registrations: async () => [
      registrationOf({
        id: "a",
        name: "Reviewer",
        state: RegistrationState.StateActive,
        bot: "reviewer",
      }),
    ],
  };
  const stop = core.stop;
  const start = core.start;
  render(<App core={core} />);
  await screen.findByRole("button", { name: "Acme, switch organization" });
  toMenu("Teams");
  await toTeamsList("Bots");
  fireEvent.click(
    within(await screen.findByRole("table")).getByRole("button", {
      name: /^reviewer/,
    }),
  );

  expect(
    await screen.findByRole("complementary", { name: "Profile of reviewer" }),
  ).toBeDefined();
  await choose("Pause…");
  await press("Pause after this task");

  expect(stop).toHaveBeenCalledWith("reviewer", "after-current");
  expect((await screen.findByRole("status")).textContent).toBe(
    "reviewer will pause after this taskUndo",
  );
  await press("Undo");

  expect(start).toHaveBeenCalledWith("reviewer");
  expect(screen.queryByRole("status")).toBeNull();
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
  await choose("Pause…");
  fireEvent.click(screen.getByRole("radio", { name: /^Now/ }));
  await press("Pause now");

  expect(core.stop).toHaveBeenCalledWith("reviewer", "now");
  expect(screen.getByRole("status").textContent).toBe("reviewer is pausedUndo");
  expect(row()).toContain("Paused");
});

test("says an old daemon cannot wait, and offers only now", async () => {
  const core = fake(busy, { tooOld: true });
  await openBot(core);
  await choose("Pause…");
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
  await choose("Pause…");
  await press("Pause after this task");

  expect(screen.getByRole("alert").textContent).toBe(
    "the daemon cannot be reached",
  );
  expect(screen.getByRole("alertdialog")).toBeDefined();
});

test("resumes a stopped bot", async () => {
  const core = fake(stopped);
  await openBot(core);
  expect(screen.queryByRole("button", { name: /Reviewing/ })).toBeNull();
  await settings("Pause or remove");

  expect(screen.queryByRole("button", { name: "Pause" })).toBeNull();
  await press("Resume");

  expect(core.start).toHaveBeenCalledWith("reviewer");
  expect(row()).toContain("Working");
});

test("cancels a pending stop from the bot's screen", async () => {
  const core = fake({ ...busy, stopping: true });
  await openBot(core);
  await settings("Pause or remove");

  await press("Don’t pause");

  expect(core.start).toHaveBeenCalledWith("reviewer");
});

test("restarts only after asking, saying the task starts over", async () => {
  const core = fake(busy);
  await openBot(core);
  await choose("Restart…");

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
      <BotProfile
        name="reviewer"
        bot={bot}
        now={Date.parse("2026-12-05T14:10:00")}
        core={core}
        changed={() => {}}
        paused={() => {}}
        close={() => {}}
      />
    </LanguageProvider>,
  );
}

test("says the state, the sections and the outcomes in Korean", async () => {
  inKorean(busy, fake(busy));

  expect(await screen.findByText("작업 중")).toBeDefined();
  expect(screen.getByRole("region", { name: "진행 중" })).toBeDefined();
  expect(
    within(screen.getByRole("region", { name: "완료" }))
      .getAllByRole("listitem")
      .map((item) => item.textContent),
  ).toEqual(["Approved PR #40913:40", "Ran the tests실패11:12"]);
  expect(screen.getByRole("region", { name: "작업" })).toBeDefined();
  expect(
    screen.getByRole("complementary", { name: "reviewer 프로필" }),
  ).toBeDefined();
});

test("says a paused bot and Resume in Korean", async () => {
  inKorean(stopped, fake(stopped));

  expect(await screen.findByText("일시 중지됨")).toBeDefined();
  expect(screen.getByRole("button", { name: "다시 시작" })).toBeDefined();
});

test("says a bot that left the PC in Korean", async () => {
  inKorean(undefined, fake(busy));

  expect(
    await screen.findByText("이 봇은 더 이상 이 PC에 없습니다."),
  ).toBeDefined();
});

test("opens the bot's own page, with Chat, and goes back to the list", async () => {
  await openBot(fake(busy));

  expect(
    screen.getByRole("heading", { level: 1, name: "reviewer" }),
  ).toBeDefined();
  expect(screen.queryByRole("table")).toBeNull();
  expect(screen.queryByRole("complementary")).toBeNull();
  expect(chatButton()).toBeDefined();
  expect(screen.getAllByRole("tab").map((one) => one.textContent)).toEqual([
    "Doing",
    "Inbox",
    expect.stringMatching(/^Automations/),
    "Skills",
    "Settings",
  ]);

  back();

  expect(await screen.findByRole("table")).toBeDefined();
});

test("is where it was left on the bot's page, and keeps an unsaved edit", async () => {
  await openBot(fake(busy));
  await settings("Instructions");
  const box = await screen.findByRole("textbox", { name: /instructions/i });
  fireEvent.change(box, { target: { value: "Not saved yet" } });
  tab("Doing");
  tab("Settings");
  // Asked anew: a box that was unmounted keeps its text too.
  expect(
    (
      screen.getByRole("textbox", {
        name: /instructions/i,
      }) as HTMLTextAreaElement
    ).value,
  ).toBe("Not saved yet");

  fireEvent.click(chatButton());
  fireEvent.click(await screen.findByRole("button", { name: "My bots" }));

  expect(
    screen.getByRole("tab", { name: "Settings" }).getAttribute("aria-selected"),
  ).toBe("true");
});

test("Access names the bot as people do", async () => {
  const core = {
    ...fake(busy),
    participants: async () => [
      {
        id: "reviewer",
        kind: "bot",
        name: "reviewer Rita",
        role: "",
        look: "",
      },
    ],
  };
  await openBot(core as never);
  await settings("Access");
  await screen.findByRole("heading", {
    name: "Allowed to reach reviewer Rita",
  });
});

test("Chat on the bot's page opens the chat with the bot, not a chat in Bots", async () => {
  const core = {
    ...fake(busy),
    participants: async () => [
      { id: "reviewer", kind: "bot", name: "reviewer", role: "", look: "" },
    ],
  };
  await openBot(core as never);
  expect(
    screen.queryByRole("textbox", { name: "Message reviewer" }),
  ).toBeNull();

  fireEvent.click(chatButton());

  expect(
    await screen.findByRole("textbox", { name: "Message to reviewer" }),
  ).toBeDefined();
});

// A Bot garam applied whose place stopped its workspace for its network
// use.
const overEgress: Bot = {
  ...busy,
  activity: { finished: [] },
  available: { status: "False", reason: "EgressLimit", since: AT },
  garam: { org: "acme", id: "d-7" },
};

test("starts a workspace its place stopped again for one who administers the organization", async () => {
  const startWorkspace = vi.fn(async () => {});
  const organizationRole = vi.fn(async () => "admin");
  const core = { ...fake(overEgress), organizationRole, startWorkspace };
  await openBot(core);

  await press(
    (await screen.findByRole("button", { name: "Start workspace again" }))
      .textContent!,
  );

  expect(organizationRole).toHaveBeenCalledWith("acme");
  expect(startWorkspace).toHaveBeenCalledWith("acme", "d-7");
  expect(screen.getByRole("status").textContent).toBe(
    "Asked garam to start the workspace again. It starts once its place reads that.",
  );
  expect(
    screen.queryByRole("button", { name: "Start workspace again" }),
  ).toBeNull();
});

test("offers no start of the workspace to a member, nor for the PC's own bot or another reason", async () => {
  for (const [bot, role] of [
    [overEgress, "member"],
    [{ ...overEgress, garam: undefined }, "owner"],
    [
      {
        ...overEgress,
        available: { status: "False", reason: "AuthExhausted", since: AT },
      },
      "owner",
    ],
  ] as const) {
    const core = {
      ...fake(bot),
      organizationRole: vi.fn(async () => role),
      startWorkspace: vi.fn(async () => {}),
    };
    await openBot(core);
    await act(async () => {});

    expect(
      screen.queryByRole("button", { name: "Start workspace again" }),
    ).toBeNull();
    // Control: the screen is the bot's.
    expect(screen.getByRole("heading", { name: "reviewer" })).toBeTruthy();
    cleanup();
  }
});

test("says the start of a workspace where garam refuses it", async () => {
  const core = {
    ...fake(overEgress),
    organizationRole: async () => "owner",
    startWorkspace: vi.fn(async () => {
      throw new Error("the bot's workspace was not stopped by its place");
    }),
  };
  await openBot(core);

  await press(
    (await screen.findByRole("button", { name: "Start workspace again" }))
      .textContent!,
  );

  expect(screen.getByRole("alert").textContent).not.toBe("");
  expect(screen.queryByRole("status")).toBeNull();
});

test("starts again a workspace stopped for a full disk, as for its network use", async () => {
  const startWorkspace = vi.fn(async () => {});
  const core = {
    ...fake({
      ...overEgress,
      available: { status: "False", reason: "DiskFull", since: AT },
    }),
    organizationRole: async () => "admin",
    startWorkspace,
  };
  await openBot(core);

  await press(
    (await screen.findByRole("button", { name: "Start workspace again" }))
      .textContent!,
  );

  expect(startWorkspace).toHaveBeenCalledWith("acme", "d-7");
});

test("deletes the bot's chat with it unless unticked", async () => {
  const core = fake(busy);
  await openBot(core);
  await choose("Delete…");

  expect(
    screen.getByRole<HTMLInputElement>("checkbox", {
      name: "Delete the chat too",
    }).checked,
  ).toBe(true);
  await press("Delete");

  expect(core.deleteBot).toHaveBeenCalledWith("reviewer", {
    conversations: true,
    permanent: false,
  });
});

test("keeps the chat of a deleted bot where unticked", async () => {
  const core = fake(busy);
  await openBot(core);
  await choose("Delete…");

  fireEvent.click(
    screen.getByRole("checkbox", { name: "Delete the chat too" }),
  );
  await press("Delete");

  expect(core.deleteBot).toHaveBeenCalledWith("reviewer", {
    conversations: false,
    permanent: false,
  });
});

test("says where the engine keeps a record of the chat deleted with the bot", async () => {
  const core = fake(busy);
  core.deleteBot.mockResolvedValueOnce(
    deleted({
      kept: { keptBy: "codex", missing: "", retries: false, botRemoved: false },
    }),
  );
  await openBot(core);
  await choose("Delete…");
  await press("Delete");

  await screen.findByText(/codex still keeps its record/);
});

test("says what is left where a delete fails part way, and what stayed once done", async () => {
  const core = fake(busy);
  core.deleteBot.mockResolvedValueOnce(
    deleted({
      deleted: false,
      left: DeleteStep.StepBot,
      kept: { keptBy: "codex", missing: "", retries: false, botRemoved: false },
    }),
  );
  await openBot(core);
  await choose("Delete…");
  await press("Delete");
  await screen.findByText(
    "Its folders and chat are gone. The stopped bot remains; delete it again.",
  );
  expect(screen.queryByText(/codex still keeps its record/)).toBeNull();

  await press("Delete");

  await screen.findByText(/codex still keeps its record/);
});

test("says a bot is kept where its secrets could not be taken back", async () => {
  const core = fake(busy);
  core.deleteBot.mockResolvedValueOnce(
    deleted({ deleted: false, left: DeleteStep.StepSecrets }),
  );
  await openBot(core);
  await choose("Delete…");

  await press("Delete");

  await screen.findByText(
    "The bot stopped. It still holds a secret you gave it, so it was not deleted; delete it again.",
  );
});

test("says why nothing went where a disk is mounted in the bot's folder", async () => {
  const core = fake(busy);
  core.deleteBot.mockResolvedValueOnce(
    deleted({ deleted: false, left: DeleteStep.StepFolders, mounted: true }),
  );
  await openBot(core);
  await choose("Delete…");

  await press("Delete");

  await screen.findByText(
    "The bot stopped and nothing was removed. Unmount the disk in its folder, then delete it again.",
  );
});

test("asks before anything is deleted where there is no trash, and cancel leaves all", async () => {
  const core = fake(busy);
  core.checkDelete.mockResolvedValueOnce({
    tooOld: false,
    trashUnavailable: true,
    mounted: false,
  });
  await openBot(core);
  await choose("Delete…");
  screen.getByText("The bot's memory and the files it made go to the trash.");
  screen.getByText("Its logins and keys are deleted for good.");

  await press("Delete");

  await screen.findByText("This PC has no trash to use. Delete for good?");
  await press("Cancel");
  expect(core.deleteBot).not.toHaveBeenCalled();
  expect(core.stop).not.toHaveBeenCalled();
});

test("deletes for good where the person says so", async () => {
  const core = fake(busy);
  core.checkDelete.mockResolvedValueOnce({
    tooOld: false,
    trashUnavailable: true,
    mounted: false,
  });
  await openBot(core);
  await choose("Delete…");
  await press("Delete");
  await screen.findByText("This PC has no trash to use. Delete for good?");

  await press("Delete for good");

  expect(core.checkDelete).toHaveBeenLastCalledWith("reviewer", true);
  expect(core.deleteBot).toHaveBeenLastCalledWith("reviewer", {
    conversations: true,
    permanent: true,
  });
});

test("deletes nothing where something is mounted in the bot's folders", async () => {
  const core = fake(busy);
  core.checkDelete.mockResolvedValueOnce({
    tooOld: false,
    trashUnavailable: false,
    mounted: true,
  });
  await openBot(core);
  await choose("Delete…");

  await press("Delete");

  await screen.findByText(/Unmount the disk/);
  expect(core.deleteBot).not.toHaveBeenCalled();
});

test("deletes nothing where the bot service is too old to delete the bot", async () => {
  const core = fake(busy);
  core.checkDelete.mockResolvedValueOnce({
    tooOld: true,
    trashUnavailable: false,
    mounted: false,
  });
  await openBot(core);
  await choose("Delete…");

  await press("Delete");

  await screen.findByText(/The garam bot service is too old/);
  expect(core.deleteBot).not.toHaveBeenCalled();
});

test("opens the bot's folders from the delete dialog", async () => {
  const core = fake(busy);
  await openBot(core);
  await choose("Delete…");

  await press("Open folder");

  expect(core.openBotFolders).toHaveBeenCalledWith("reviewer");
  expect(core.deleteBot).not.toHaveBeenCalled();
});

test("offers no folders to open where bots work apart", async () => {
  const core = fake(busy);
  render(
    <PlatformContext
      value={{ os: "darwin", botsHere: true, noBots: "", botsApart: true }}
    >
      <App core={core} />
    </PlatformContext>,
  );
  fireEvent.click(screen.getByRole("button", { name: "My bots" }));
  fireEvent.click(
    within(await screen.findByRole("table")).getByRole("button", {
      name: /^reviewer/,
    }),
  );
  await choose("Delete…");

  await screen.findByRole("button", { name: "Delete" });
  expect(screen.queryByRole("button", { name: "Open folder" })).toBeNull();
});

test("Delete on a bot's row asks in that bot's profile", async () => {
  const user = userEvent.setup();
  render(<App core={fake(busy)} />);
  fireEvent.click(screen.getByRole("button", { name: "My bots" }));
  await user.click(
    await screen.findByRole("button", { name: "Menu of reviewer" }),
  );
  await user.click(screen.getByRole("menuitem", { name: "Delete" }));

  expect(
    await screen.findByRole("alertdialog", { name: "Delete reviewer?" }),
  ).toBeDefined();
});

// A core that keeps one skill of the person's own, given to reviewer.
const withSkills = () => ({
  ...fake(busy),
  participants: async () => [
    { id: "reviewer", kind: "bot", name: "reviewer", role: "", look: "" },
  ],
  library: {
    orgReferences: async () => [],
    skills: async () => [
      {
        id: "sk-1",
        name: "Mail replies",
        summary: "Writes replies",
        kind: "own",
        allBots: false,
        bots: ["reviewer"],
        allOff: false,
        off: null,
      },
    ],
    ownBots: async (ids: string[]) => ids,
    garamSkill: async () => "",
    participants: async () => [],
  },
});

test("the panel beside the chat says how many skills, and leads to the page's tab", async () => {
  await openBot(withSkills() as never);
  expect(await screen.findByRole("tab", { name: "Skills 1" })).toHaveProperty(
    "ariaSelected",
    "false",
  );
  fireEvent.click(chatButton());
  const head = await screen.findByRole("heading", {
    level: 1,
    name: "reviewer",
  });
  fireEvent.click(within(head).getByRole("button"));

  const panel = screen.getByRole("complementary", {
    name: "Profile of reviewer",
  });
  fireEvent.click(
    await within(panel).findByRole("button", { name: "Skills 1" }),
  );

  expect(screen.queryByRole("complementary")).toBeNull();
  expect(
    (await screen.findByRole("tab", { name: "Skills 1" })).getAttribute(
      "aria-selected",
    ),
  ).toBe("true");
  expect(await screen.findByText("Mail replies")).toBeDefined();
});

test("the page's menu pauses and deletes as the row's does", async () => {
  await openBot(fake(busy));

  fireEvent.keyDown(screen.getByRole("button", { name: "Menu of reviewer" }), {
    key: "Enter",
  });
  expect(
    (await screen.findAllByRole("menuitem")).map((one) => one.textContent),
  ).toEqual(["Chat", "Pause", "Delete"]);
  fireEvent.click(screen.getByRole("menuitem", { name: "Delete" }));

  expect(
    await screen.findByRole("checkbox", { name: "Delete the chat too" }),
  ).toBeDefined();
});

test("the page's menu opens the chat, for a screen too narrow for the button", async () => {
  await openBot(fake(busy));

  fireEvent.keyDown(screen.getByRole("button", { name: "Menu of reviewer" }), {
    key: "Enter",
  });
  fireEvent.click(await screen.findByRole("menuitem", { name: "Chat" }));

  expect(screen.queryByRole("tab", { name: "Doing" })).toBeNull();
});

test.each([Fault.Unresponsive, Fault.FailedStart])(
  "offers help beside a bot that is stuck: %s",
  async (fault) => {
    const openLink = vi.fn();
    const core = fake({
      ...busy,
      fault,
      available: { status: "False", reason: "NotAnswering", since: AT },
    });
    await openBot({ ...core, web: async () => "https://garam.sh", openLink });

    await press("Get help");

    expect(openLink).toHaveBeenCalledWith("https://garam.sh/help#bot-stuck");
  },
);

test("offers no help beside a bot at its work", async () => {
  await openBot(fake(busy));

  expect(await screen.findByText("Reviewing PR #412")).toBeDefined();
  expect(screen.queryByRole("button", { name: "Get help" })).toBeNull();
});
