import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi, it } from "vitest";

import type { Core } from "../core/place";
import { stubCore } from "../testing/stubCore";
import { WorkspaceKind } from "./workspaceKind";
import { type Platform, PlatformContext } from "../lib/platform";
import { WorkspaceDefault } from "./WorkspaceDefault";

// Stands for the second kind of workspace a microVM brings back (#3007).
const MICROVM = "microvm" as WorkspaceKind;

afterEach(cleanup);

const open = async (over: Partial<Core> = {}) => {
  const setWorkspaceDefault = vi.fn<Core["setWorkspaceDefault"]>(
    async (kind) => ({ kind, restarts: [] }),
  );
  const core = stubCore({
    workspaceKinds: async () => [
      { kind: WorkspaceKind.KindHostSandbox, ready: true, message: "" },
      { kind: MICROVM, ready: true, message: "" },
    ],
    previewWorkspaceDefault: async (kind) => ({
      kind,
      restarts: ["mira", "kai"],
    }),
    setWorkspaceDefault,
    ...over,
  });
  await act(async () => {
    render(<WorkspaceDefault core={core} />);
  });
  return setWorkspaceDefault;
};

const select = () =>
  screen.getByRole<HTMLSelectElement>("combobox", {
    name: "Default workspace",
  });

const pick = (kind: string) =>
  act(async () => {
    fireEvent.change(select(), { target: { value: kind } });
  });

test("shows the default the core keeps", async () => {
  await open();

  expect(select().value).toBe("host-sandbox");
});

test("says how many bots restart before the change is kept", async () => {
  const setWorkspaceDefault = await open();

  await pick("microvm");

  expect(screen.getByRole("status").textContent).toBe(
    "2 bots restart for this, each after its current task.",
  );
  expect(setWorkspaceDefault).not.toHaveBeenCalled();
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Change default" }));
  });

  expect(setWorkspaceDefault).toHaveBeenCalledWith("microvm");
  expect(screen.queryByRole("status")).toBeNull();
  expect(select().value).toBe("microvm");
});

test("keeps nothing where the person cancels", async () => {
  const setWorkspaceDefault = await open();

  await pick("microvm");
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  });

  expect(setWorkspaceDefault).not.toHaveBeenCalled();
  expect(select().value).toBe("host-sandbox");
});

test("says no bot restarts where none follows the default", async () => {
  await open({
    previewWorkspaceDefault: async (kind) => ({ kind, restarts: [] }),
  });

  await pick("microvm");

  expect(screen.getByRole("status").textContent).toBe(
    "No bot restarts for this.",
  );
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

  const container = screen
    .getAllByRole<HTMLOptionElement>("option")
    .find((option) => option.value === "microvm")!;
  expect(container.disabled).toBe(true);
  expect(container.textContent).toBe(
    "microvm (this PC can’t run it: no microVM answers)",
  );
});

test("says why the default was not changed", async () => {
  await open({
    setWorkspaceDefault: async () => {
      throw new Error("kai: down");
    },
  });

  await pick("microvm");
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Change default" }));
  });

  expect(screen.getByRole("alert").textContent).toContain("kai: down");
});

test("shows no choice, only where bots work, while one kind is all there is", async () => {
  const core = stubCore({});
  await act(async () => {
    render(<WorkspaceDefault core={core} />);
  });

  expect(screen.queryByRole("combobox")).toBeNull();
  expect(
    screen.getByText("Bots work in an OS sandbox on this PC."),
  ).toBeTruthy();
});

it("says of bots that work in a space apart that they do, not the sandbox", async () => {
  const apart: Platform = {
    os: "darwin",
    botsHere: true,
    noBots: "",
    botsApart: true,
  };
  await act(async () => {
    render(
      <PlatformContext.Provider value={apart}>
        <WorkspaceDefault core={stubCore({ workspaceKinds: async () => [] })} />
      </PlatformContext.Provider>,
    );
  });
  screen.getByText(/in a separate space/);
  expect(screen.queryByText(/sandbox/)).toBeNull();
});
