import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { BotIsolationStatus } from "./BotIsolationStatus";
import { LanguageProvider } from "../i18n";
import { Gap, IsolationState, WorkspaceKind } from "./workspaceKind";

// Stands for the second kind of workspace a microVM brings back (#3007).
const MICROVM = "microvm" as WorkspaceKind;

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const isolated = {
  state: IsolationState.IsolationIsolated,
  isolation: {
    kind: MICROVM,
    isolated: true,
    ownWorkspaceOnly: true,
    gaps: [],
  },
};

test("shows an isolated bot as isolated and tells nothing of other organizations", async () => {
  render(
    <>
      <BotIsolationStatus
        core={{
          botIsolation: async () => isolated,
          botMixed: async () => ({ count: 1, mixed: false }),
        }}
        bot="ada"
      />
    </>,
  );
  await waitFor(() => screen.getByText(/Isolated: it works in a microVM/));
  expect(screen.queryByRole("status")).toBeNull();
});

test("shows what the PC cannot close and the notice of mixed organizations", async () => {
  render(
    <>
      <BotIsolationStatus
        core={{
          botIsolation: async () => ({
            state: IsolationState.IsolationAsIs,
            isolation: {
              kind: WorkspaceKind.KindHostSandbox,
              isolated: false,
              ownWorkspaceOnly: false,
              gaps: [Gap.GapSharedKernel, Gap.GapDeveloperMode],
            },
          }),
          botMixed: async () => ({ count: 3, mixed: true }),
        }}
        bot="ada"
      />
    </>,
  );
  await waitFor(() => screen.getByText(/OS sandbox: it shares this PC/));
  screen.getByText(/shares this PC’s kernel/);
  screen.getByText(/Isolation is off: it can see/);
  expect(screen.getByRole("status").textContent).toContain("3 organizations");
});

test("shows an unknown isolation as unknown", async () => {
  render(
    <>
      <BotIsolationStatus
        core={{
          botIsolation: async () => ({
            state: IsolationState.IsolationUnknown,
            isolation: {
              kind: WorkspaceKind.KindHostSandbox,
              isolated: false,
              ownWorkspaceOnly: false,
              gaps: [Gap.GapSharedKernel, Gap.GapUnknown],
            },
          }),
          botMixed: async () => ({ count: 0, mixed: false }),
        }}
        bot="ada"
      />
    </>,
  );
  await waitFor(() => screen.getByText(/Unknown: this PC can’t say/));
});

test("shows a container's gap and the daemon's silence on developer mode", async () => {
  render(
    <BotIsolationStatus
      core={{
        botIsolation: async () => ({
          state: IsolationState.IsolationUnknown,
          isolation: {
            kind: WorkspaceKind.KindHostSandbox,
            isolated: false,
            ownWorkspaceOnly: false,
            gaps: [Gap.GapSharedKernel, Gap.GapUnknown],
          },
        }),
        botMixed: async () => ({ count: 0, mixed: false }),
      }}
      bot="ada"
    />,
  );
  await waitFor(() =>
    screen.getByText(/doesn’t say whether its isolation is off/),
  );
});

test("shows the host sandbox as an OS sandbox", async () => {
  render(
    <BotIsolationStatus
      core={{
        botIsolation: async () => ({
          state: IsolationState.IsolationAsIs,
          isolation: {
            kind: WorkspaceKind.KindHostSandbox,
            isolated: false,
            ownWorkspaceOnly: true,
            gaps: [Gap.GapSharedKernel],
          },
        }),
        botMixed: async () => ({ count: 0, mixed: false }),
      }}
      bot="ada"
    />,
  );
  await waitFor(() => screen.getByText(/OS sandbox: it shares this PC/));
  screen.getByText(/shares this PC’s kernel/);
});

test("says the shell of a host sandbox bot can read the PC's engine login", async () => {
  render(
    <BotIsolationStatus
      core={{
        botIsolation: async () => ({
          state: IsolationState.IsolationAsIs,
          isolation: {
            kind: WorkspaceKind.KindHostSandbox,
            isolated: false,
            ownWorkspaceOnly: true,
            gaps: [Gap.GapSharedKernel, Gap.GapShellReadsLogin],
          },
        }),
        botMixed: async () => ({ count: 0, mixed: false }),
      }}
      bot="ada"
    />,
  );
  await waitFor(() =>
    screen.getByText(/Its shell can read the engine’s sign-in/),
  );
});

test("says so where the mix of organizations cannot be read", async () => {
  render(
    <BotIsolationStatus
      core={{
        botIsolation: async () => isolated,
        botMixed: async () => {
          throw new Error("hub down");
        },
      }}
      bot="ada"
    />,
  );
  await waitFor(() => screen.getByRole("alert"));
  expect(screen.getByRole("alert").textContent).toContain("hub down");
});

test("says the isolation and the mix of organizations in Korean", async () => {
  localStorage.setItem("garam-desktop:language", "ko");
  render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      <BotIsolationStatus
        core={{
          botIsolation: async () => isolated,
          botMixed: async () => ({ count: 2, mixed: true }),
        }}
        bot="ada"
      />
    </LanguageProvider>,
  );
  await waitFor(() => screen.getByText(/격리됨: 이 봇만의 microVM/));
  expect(screen.getByRole("status").textContent).toContain("2개 조직");
});
