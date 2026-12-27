import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { Kind } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import { type Bot, type Core, Fault } from "../core/place";
import { stubCore } from "../testing/stubCore";
import { WorkspaceKind } from "./workspaceKind";
import { WorkspaceKindSetting } from "./WorkspaceKindSetting";

// Stands for the second kind of workspace a microVM brings back (#3007).
const MICROVM = "microvm" as WorkspaceKind;

afterEach(cleanup);

const AT = "2026-12-05T14:02:00";

const bot: Bot = {
  name: "reviewer",
  owner: "cluster",
  origin: Origin.OriginAPI,
  revision: "1",
  role: "Reviews pull requests",
  harness: "claude-code",
  model: "",
  stopped: false,
  stopping: false,
  available: { status: "True", reason: "Available", since: AT },
  fault: Fault.NoFault,
  activity: {
    current: { summary: "Reviewing PR #412", startedAt: AT },
    finished: [],
  },
};

const member = (workspaceKind = WorkspaceKind.$zero) => ({
  id: "reviewer",
  kind: Kind.KindBot,
  name: "Reviewer",
  role: "",
  look: "",
  workspaceKind,
});

const changed = vi.fn();

const open = async (over: Partial<Core> = {}) => {
  const setWorkspaceKind = vi.fn<Core["setWorkspaceKind"]>(async () =>
    member(),
  );
  const core = stubCore({
    workspaceKinds: async () => [
      { kind: WorkspaceKind.KindHostSandbox, ready: true, message: "" },
      { kind: MICROVM, ready: true, message: "" },
    ],
    participants: async () => [member()],
    setWorkspaceKind,
    ...over,
  });
  await act(async () => {
    render(
      <WorkspaceKindSetting
        core={core}
        bot={bot}
        now={Date.parse(AT)}
        changed={changed}
      />,
    );
  });
  return setWorkspaceKind;
};

const select = () =>
  screen.getByRole<HTMLSelectElement>("combobox", { name: "Workspace" });

const options = () =>
  screen.getAllByRole("option").map((option) => option.textContent);

test("shows that the bot follows the PC's default, with what it is", async () => {
  await open();

  expect(select().value).toBe("follow");
  expect(options()[0]).toBe("PC default (OS sandbox)");
});

test("marks the kinds this PC cannot run and does not offer them", async () => {
  await open({
    workspaceKinds: async () => [
      { kind: WorkspaceKind.KindHostSandbox, ready: true, message: "" },
      {
        kind: MICROVM,
        ready: false,
        message: "no microVM answers",
      },
    ],
  });

  expect(options()).toEqual([
    "PC default (OS sandbox)",
    "OS sandbox",
    "microvm (this PC can’t run it: no microVM answers)",
  ]);
  const disabled = screen
    .getAllByRole<HTMLOptionElement>("option")
    .filter((option) => option.disabled)
    .map((option) => option.value);
  expect(disabled).toEqual(["microvm"]);
});

test("asks first, says the change waits for the task, and changes through the core", async () => {
  const setWorkspaceKind = await open();

  await act(async () => {
    fireEvent.change(select(), { target: { value: "microvm" } });
  });

  expect(setWorkspaceKind).not.toHaveBeenCalled();
  expect(screen.getByRole("alertdialog").textContent).toContain(
    "The change waits for this task to end, then restarts the bot.",
  );
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Change workspace" }));
  });

  expect(setWorkspaceKind).toHaveBeenCalledWith("reviewer", "microvm");
  expect(changed).toHaveBeenCalled();
  expect(select().value).toBe("microvm");
});

test("follows the default again by an empty kind", async () => {
  const setWorkspaceKind = await open({
    participants: async () => [member(MICROVM)],
  });
  expect(select().value).toBe("microvm");

  await act(async () => {
    fireEvent.change(select(), { target: { value: "follow" } });
  });
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Change workspace" }));
  });

  expect(setWorkspaceKind).toHaveBeenCalledWith("reviewer", "");
});

test("keeps the dialog and says why where the core refuses", async () => {
  await open({
    setWorkspaceKind: async () => {
      throw new Error("this PC cannot run that kind of workspace");
    },
  });

  await act(async () => {
    fireEvent.change(select(), { target: { value: "microvm" } });
  });
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Change workspace" }));
  });

  expect(screen.getByRole("alert").textContent).toContain(
    "this PC cannot run that kind of workspace",
  );
  expect(screen.getByRole("alertdialog")).toBeTruthy();
});

test("shows nothing for a bot the hub does not hold", async () => {
  await open({ participants: async () => [] });

  expect(screen.queryByRole("combobox")).toBeNull();
});

test("shows no choice while one kind is all there is", async () => {
  await open({ workspaceKinds: stubCore({}).workspaceKinds });

  expect(screen.queryByRole("combobox")).toBeNull();
});
