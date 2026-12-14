import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";

import { DaemonSection } from "./DaemonSection";
import { LanguageProvider } from "./i18n";
import {
  type DaemonStatus,
  DeveloperOutcome,
  EngineLoginOutcome,
  ListingState,
  StartOutcome,
} from "./place";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const answer = (
  developerMode: boolean,
  developerModeKnown = true,
): DaemonStatus => ({
  state: ListingState.ListingRead,
  status: {
    version: "0.1.0",
    kind: "pc",
    providers: [],
    developerModeKnown,
    developerMode,
  },
  detail: "",
  user: "",
  daemonOlder: false,
});

// A daemon that reads `first`, then `then` once its restart is asked for.
const core = (first: DaemonStatus, then: DaemonStatus = first) => {
  let asked = false;
  return {
    daemonStatus: vi.fn(async () => (asked ? then : first)),
    startService: vi.fn(async () => ({
      outcome: StartOutcome.Started,
      detail: "",
    })),
    importEngineLogin: async () => ({
      outcome: EngineLoginOutcome.EngineLoginImported,
      detail: "",
    }),
    setDeveloperMode: vi.fn(async (_on: boolean) => {
      asked = true;
      return { outcome: DeveloperOutcome.DeveloperChanged, detail: "" };
    }),
  };
};

const korean = (ui: React.ReactNode) => {
  localStorage.setItem("garam-desktop:language", "ko");
  return render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      {ui}
    </LanguageProvider>,
  );
};

it("says developer mode is off and asks before it turns it on", async () => {
  const c = core(answer(false), answer(true));
  render(<DaemonSection core={c} />);

  expect(await screen.findByText(/Developer mode is off/)).toBeTruthy();
  fireEvent.click(
    screen.getByRole("button", { name: /Turn on developer mode/ }),
  );
  // The warning comes first, and nothing is asked of the system yet.
  expect(await screen.findByText(/run with no sandbox/)).toBeTruthy();
  expect(c.setDeveloperMode).not.toHaveBeenCalled();

  fireEvent.click(screen.getByRole("button", { name: "Turn on" }));

  await waitFor(() => expect(c.setDeveloperMode).toHaveBeenCalledWith(true));
  expect(await screen.findByText(/Developer mode is on/)).toBeTruthy();
});

it("changes nothing when the person cancels", async () => {
  const c = core(answer(false));
  render(<DaemonSection core={c} />);

  fireEvent.click(
    await screen.findByRole("button", { name: /Turn on developer mode/ }),
  );
  fireEvent.click(await screen.findByRole("button", { name: "Cancel" }));

  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  expect(c.setDeveloperMode).not.toHaveBeenCalled();
});

it("turns developer mode off from the state it reads", async () => {
  const c = core(answer(true), answer(false));
  render(<DaemonSection core={c} />);

  fireEvent.click(
    await screen.findByRole("button", { name: /Turn off developer mode/ }),
  );
  fireEvent.click(await screen.findByRole("button", { name: "Turn off" }));

  await waitFor(() => expect(c.setDeveloperMode).toHaveBeenCalledWith(false));
  expect(await screen.findByText(/Developer mode is off/)).toBeTruthy();
});

it("says why the change was refused and keeps the state it read", async () => {
  const c = core(answer(false));
  c.setDeveloperMode.mockResolvedValueOnce({
    outcome: DeveloperOutcome.DeveloperRefused,
    detail: "",
  });
  render(<DaemonSection core={c} />);

  fireEvent.click(
    await screen.findByRole("button", { name: /Turn on developer mode/ }),
  );
  fireEvent.click(await screen.findByRole("button", { name: "Turn on" }));

  expect((await screen.findByRole("alert")).textContent).toMatch(
    /password was not accepted/,
  );
  expect(screen.getByText(/Developer mode is off/)).toBeTruthy();
});

it("says so where the daemon still reads on after turning it off", async () => {
  render(<DaemonSection core={core(answer(true))} />);

  fireEvent.click(
    await screen.findByRole("button", { name: /Turn off developer mode/ }),
  );
  fireEvent.click(await screen.findByRole("button", { name: "Turn off" }));

  expect((await screen.findByRole("alert")).textContent).toMatch(
    /still runs in developer mode/,
  );
});

it("does not read a daemon that cannot say as having it off", async () => {
  render(<DaemonSection core={core(answer(false, false))} />);

  expect(await screen.findByText(/too old to say/)).toBeTruthy();
  expect(screen.queryByRole("button", { name: /developer mode/ })).toBeNull();
});

it("is in Korean", async () => {
  const c = core(answer(false), answer(true));
  korean(<DaemonSection core={c} />);

  expect(await screen.findByText(/개발자 모드가 꺼져 있습니다/)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "개발자 모드 켜기…" }));
  expect(await screen.findByText("개발자 모드를 켜시겠습니까?")).toBeTruthy();
  expect(screen.getByText(/샌드박스 없이 실행됩니다/)).toBeTruthy();
  expect(screen.getByText(/이 PC에서 비밀번호를 요청합니다/)).toBeTruthy();

  fireEvent.click(screen.getByRole("button", { name: "켜기" }));

  expect(await screen.findByText(/개발자 모드가 켜져 있습니다/)).toBeTruthy();
});
