import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, test, vi } from "vitest";

import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { App } from "../App";
import { Kind } from "../core/hub";
import { stubAccount } from "../testing/stubAccount";
import { stubLogin } from "../testing/stubLogin";
import { stubSettings } from "../testing/stubSettings";
import { stubHub } from "../testing/stubHub";
import { stubWorkspace } from "../bots/workspaceKind";
import { stubOrganization } from "../testing/stubOrganization";
import { stubCowork } from "../testing/stubCowork";
import { stubRegisteredBots } from "../testing/stubRegisteredBots";
import {
  AdmitOutcome,
  type Core,
  type DaemonStart,
  DeleteStep,
  Fault,
  type Listing,
  ListingState,
  MemoryState,
  StartOutcome,
} from "../core/place";
import { LanguageProvider } from "../i18n";
import { NotAdmitted, ServiceDown, Unsupported } from "./PlaceState";

afterEach(cleanup);

// A listing that holds what over gives and else the zero value of each.
const listing = (over: Partial<Listing>): Listing => ({
  state: ListingState.ListingRead,
  bots: [],
  detail: "",
  user: "",
  daemonOlder: false,
  ...over,
});

const DOWN = listing({
  state: ListingState.ListingDown,
  detail: "connect: no such file",
});

function coreOf(listing: Listing, over: Partial<Core> = {}): Core {
  return {
    ...stubAccount,
    ...stubLogin,
    ...stubSettings,
    ...stubHub,
    ...stubWorkspace,
    ...stubOrganization,
    ...stubCowork,
    ...stubRegisteredBots,
    // A PC that has made a bot: one with none opens on naming its first
    // and starts the service itself (FirstRun.test.tsx).
    participants: async () => [
      { id: "loa", kind: Kind.KindBot, name: "Loa", role: "", look: "" },
    ],
    listBots: async () => listing,
    daemonStatus: async () => ({
      state: listing.state,
      status: {
        version: "0.1.0",
        kind: "pc",
        providers: [],
        developerModeKnown: true,
        developerMode: false,
      },
      detail: listing.detail,
      user: listing.user,
      daemonOlder: listing.daemonOlder,
    }),
    startService: async () => ({ outcome: StartOutcome.Started, detail: "" }),
    moveSystemState: async () => ({
      outcome: StartOutcome.Started,
      detail: "",
    }),
    startLeavingSystemState: async () => ({
      outcome: StartOutcome.Started,
      detail: "",
    }),
    admit: async () => ({ outcome: AdmitOutcome.Admitted, detail: "" }),
    setBotsMemory: async () => {},
    onOpenBot: () => () => {},
    onAccessNotice: () => () => {},
    onRegistrationEnded: () => () => {},
    accessTrouble: async () => [],
    onOpenChat: () => () => {},
    onLinkOpened: () => () => {},
    onWalk: () => () => {},
    takeLink: async () => null,
    copy: async () => {},
    stop: async () => ({ afterCurrentUnsupported: false }),
    start: async () => ({ notReconnected: false }),
    restart: async () => {},
    deleteBot: async () => ({
      deleted: true,
      afterCurrentUnsupported: false,
      trashUnavailable: false,
      left: DeleteStep.$zero,
      mounted: false,
      kept: { keptBy: "", missing: "", retries: false, botRemoved: false },
    }),
    openBotFolders: async () => {},
    leftFolders: async () => [],
    checkDelete: async () => ({
      tooOld: false,
      trashUnavailable: false,
      mounted: false,
    }),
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
    openLink: () => {},
    ...over,
  };
}

async function show(core: Core) {
  render(<App core={core} />);
  return (await screen.findByRole("heading", { level: 1 })).textContent;
}

const press = (name: string) =>
  act(async () => {
    fireEvent.click(screen.getByRole("button", { name }));
  });

test("says plainly the service is off and that nothing is lost, offering only turning it on", async () => {
  expect(await show(coreOf(DOWN))).toBe("The bot service on this PC is off");
  expect(screen.getByText(/Nothing is lost/)).toBeDefined();
  expect(screen.getByRole("button", { name: "Turn it back on" })).toBeDefined();
  expect(screen.queryByRole("button", { name: "What happened?" })).toBeNull();
  expect(document.body.textContent).not.toContain("no such file");
});

test("starts the service and reads the place again", async () => {
  const listBots = vi
    .fn<() => Promise<Listing>>()
    .mockResolvedValueOnce(DOWN)
    .mockResolvedValue(listing({}));
  await show(coreOf(DOWN, { listBots }));

  await press("Turn it back on");

  // With the place read, the PC's bot's chat opens.
  expect(
    await screen.findByRole("heading", { level: 1, name: "Loa" }),
  ).toBeDefined();
});

test.each<[DaemonStart, string]>([
  [
    { outcome: StartOutcome.NoPkexec, detail: "" },
    "This PC can’t ask for your password here.",
  ],
  [
    { outcome: StartOutcome.Refused, detail: "" },
    "The password was not accepted.",
  ],
  [
    { outcome: StartOutcome.StartFailed, detail: "Unit not found." },
    "The service did not start: Unit not found.",
  ],
])("offers the command to copy after %o", async (answer, why) => {
  const copy = vi.fn(async () => {});
  await show(coreOf(DOWN, { startService: async () => answer, copy }));

  await press("Turn it back on");
  await press("Copy");

  expect(screen.getByRole("alert").textContent).toBe(
    `${why} You can start it from a terminal:`,
  );
  expect(copy).toHaveBeenCalledWith(
    "systemctl --user enable --now garam-bot-daemon.service",
  );
});

const FOUND: DaemonStart = {
  outcome: StartOutcome.SystemStateFound,
  detail: "",
};

test("asks before moving an earlier install's bots, and moves them", async () => {
  const listBots = vi
    .fn<() => Promise<Listing>>()
    .mockResolvedValueOnce(DOWN)
    .mockResolvedValue(listing({}));
  const moveSystemState = vi.fn(async () => ({
    outcome: StartOutcome.Started,
    detail: "",
  }));
  const startLeavingSystemState = vi.fn(async () => ({
    outcome: StartOutcome.Started,
    detail: "",
  }));
  await show(
    coreOf(DOWN, {
      listBots,
      startService: async () => FOUND,
      moveSystemState,
      startLeavingSystemState,
    }),
  );

  await press("Turn it back on");

  expect(screen.getByText(/bots from an earlier install/)).toBeDefined();
  expect(moveSystemState).not.toHaveBeenCalled();

  await press("Move them");

  expect(
    await screen.findByRole("heading", { level: 1, name: "Loa" }),
  ).toBeDefined();
  expect(moveSystemState).toHaveBeenCalledOnce();
  expect(startLeavingSystemState).not.toHaveBeenCalled();
});

test("says why the bots were not moved, and starts without them", async () => {
  const startLeavingSystemState = vi.fn(async () => ({
    outcome: StartOutcome.Started,
    detail: "",
  }));
  await show(
    coreOf(DOWN, {
      startService: async () => FOUND,
      moveSystemState: async () => ({
        outcome: StartOutcome.Refused,
        detail: "",
      }),
      startLeavingSystemState,
    }),
  );

  await press("Turn it back on");
  await press("Move them");

  expect(screen.getByRole("alert").textContent).toBe(
    "The password was not accepted.",
  );

  await press("Start without them");

  expect(startLeavingSystemState).toHaveBeenCalledOnce();
});

test("asks once to allow the account and reads the place again", async () => {
  const listBots = vi
    .fn<() => Promise<Listing>>()
    .mockResolvedValueOnce(
      listing({
        state: ListingState.ListingNotAdmitted,
        detail: "permission denied",
        user: "mira",
      }),
    )
    .mockResolvedValue(listing({}));
  const admit = vi.fn<Core["admit"]>(async () => ({
    outcome: AdmitOutcome.Admitted,
    detail: "",
  }));
  render(
    <App
      core={coreOf(
        listing({
          state: ListingState.ListingNotAdmitted,
          detail: "permission denied",
          user: "mira",
        }),
        { listBots, admit },
      )}
    />,
  );

  // With the place read, the PC's bot's chat opens.
  expect(
    await screen.findByRole("heading", { level: 1, name: "Loa" }),
  ).toBeDefined();
  expect(admit).toHaveBeenCalledTimes(1);
});

test("says why the account was not allowed and offers it again", async () => {
  const admit = vi
    .fn<Core["admit"]>()
    .mockResolvedValueOnce({ outcome: AdmitOutcome.AdmitRefused, detail: "" })
    .mockResolvedValue({ outcome: AdmitOutcome.Admitted, detail: "" });
  render(
    <App
      core={coreOf(
        listing({ state: ListingState.ListingNotAdmitted, user: "mira" }),
        { admit },
      )}
    />,
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "The password was not accepted.",
  );
  expect(admit).toHaveBeenCalledTimes(1);

  await press("Try again");

  expect(admit).toHaveBeenCalledTimes(2);
});

test("says what a failed admit reported", async () => {
  const admit = async () => ({
    outcome: AdmitOutcome.AdmitFailed,
    detail: 'garam-bot: unknown command "admit"',
  });
  render(
    <App
      core={coreOf(
        listing({ state: ListingState.ListingNotAdmitted, user: "mira" }),
        { admit },
      )}
    />,
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    'The account was not allowed: garam-bot: unknown command "admit".',
  );
});

test("asks once for the run, not again when the screen returns", async () => {
  const asked = { current: false };
  const admit = vi.fn<Core["admit"]>(async () => ({
    outcome: AdmitOutcome.AdmitRefused,
    detail: "",
  }));
  const core = coreOf(
    listing({ state: ListingState.ListingNotAdmitted, user: "mira" }),
    { admit },
  );
  const view = () => (
    <NotAdmitted
      core={core}
      user="mira"
      detail=""
      busy={false}
      retry={() => {}}
      asked={asked}
    />
  );

  const first = render(view());
  await screen.findByRole("alert");
  expect(admit).toHaveBeenCalledTimes(1);

  first.unmount();
  render(view());
  await screen.findByRole("button", { name: "Allow this account" });

  expect(screen.queryByRole("alert")).toBeNull();
  expect(admit).toHaveBeenCalledTimes(1);
});

test("says where a command could not be copied", async () => {
  const copy = async () => {
    throw new Error("no clipboard");
  };
  await show(
    coreOf(DOWN, {
      startService: async () => ({ outcome: StartOutcome.Refused, detail: "" }),
      copy,
    }),
  );

  await press("Turn it back on");
  await press("Copy");

  expect(screen.getByRole("button", { name: "Couldn’t copy" })).toBeDefined();
});

test.each([
  [false, "Update garam to see this PC", "garam-desktop"],
  [true, "Update the garam bot service to see this PC", "garam-bot-daemon"],
])(
  "says what to update where the daemon is older: %s",
  async (daemonOlder, title, packageName) => {
    const core = coreOf(
      listing({
        state: ListingState.ListingUnsupported,
        detail: "it serves [v1alpha1 1.0.0]",
        daemonOlder,
      }),
    );

    expect(await show(core)).toBe(title);
    expect(screen.getByText(packageName)).toBeDefined();
    expect(screen.getByText(/Your bots keep working/)).toBeDefined();
  },
);

test("opens the screen of the bot a notification names", async () => {
  let open = (_: string) => {};
  const core = coreOf(
    listing({
      bots: [
        {
          name: "tester",
          owner: "",
          origin: Origin.OriginFile,
          revision: "",
          role: "",
          harness: "claude-code",
          model: "",
          stopped: false,
          stopping: false,
          activity: { finished: [] },
          fault: Fault.NoFault,
        },
      ],
    }),
    {
      participants: async () => [],
      onOpenBot: (callback) => {
        open = callback;
        return () => {};
      },
    },
  );
  render(<App core={core} />);
  await screen.findByRole("button", { name: "New bot" });

  act(() => open("tester"));

  expect(
    screen.getByRole("heading", { level: 1, name: "tester" }),
  ).toBeDefined();
});

const inKorean = (view: ReactNode) =>
  render(
    <LanguageProvider
      core={
        {
          language: async () => "ko",
          setLanguage: async (kept: string) => kept,
        } as never
      }
    >
      {view}
    </LanguageProvider>,
  );

test("says the service is down, and why it did not start, in Korean", async () => {
  const core = coreOf(DOWN, {
    startService: async () => ({ outcome: StartOutcome.Refused, detail: "" }),
  });
  inKorean(<ServiceDown core={core} detail="" busy={false} retry={() => {}} />);

  expect(
    await screen.findByRole("heading", {
      name: "이 PC의 봇 서비스가 꺼져 있습니다",
    }),
  ).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "다시 켜기" }));
  expect((await screen.findByRole("alert")).textContent).toBe(
    "비밀번호가 받아들여지지 않았습니다. 터미널에서 직접 시작할 수 있습니다:",
  );
  expect(screen.getByRole("button", { name: "복사" })).toBeDefined();
});

test("says an account that is not allowed, in Korean", async () => {
  inKorean(
    <NotAdmitted
      core={coreOf(DOWN, {
        admit: async () => ({
          outcome: AdmitOutcome.AdmitFailed,
          detail: "x.",
        }),
      })}
      user="mira"
      detail=""
      busy={false}
      retry={() => {}}
      asked={{ current: false }}
    />,
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "계정을 허용하지 못했습니다: x.",
  );
  expect(screen.getByRole("button", { name: "다시 시도" })).toBeDefined();
  expect(screen.getByText("무슨 일이 있었습니까?")).toBeDefined();
  expect(screen.getByText(/mira 계정을 허용해 주세요/)).toBeDefined();
});

test("says which package to update, around its name, in Korean", async () => {
  inKorean(<Unsupported daemonOlder detail="" busy={false} retry={() => {}} />);

  expect(
    await screen.findByRole("heading", {
      name: "이 PC를 보려면 garam 봇 서비스를 업데이트해 주세요",
    }),
  ).toBeDefined();
  expect(screen.getByText("garam-bot-daemon").tagName).toBe("CODE");
  expect(screen.getByText("garam-bot-daemon").parentElement?.textContent).toBe(
    "이 앱을 설치한 방법 그대로 더 새로운 garam-bot-daemon 패키지를 설치한 뒤, 서비스를 다시 시작해 주세요.",
  );
  expect(screen.getByRole("button", { name: "다시 확인" })).toBeDefined();
});

test.each<DaemonStart>([{ outcome: StartOutcome.Refused, detail: "" }, FOUND])(
  "offers help beside a service that did not turn on: %o",
  async (answer) => {
    const openLink = vi.fn();
    await show(
      coreOf(DOWN, {
        startService: async () => answer,
        moveSystemState: async () => ({
          outcome: StartOutcome.Refused,
          detail: "",
        }),
        web: async () => "https://garam.sh",
        openLink,
      }),
    );

    await press("Turn it back on");
    if (answer === FOUND) await press("Move them");
    await press("Get help");

    expect(openLink).toHaveBeenCalledWith("https://garam.sh/help#contact");
  },
);
