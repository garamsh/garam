import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type { Core } from "./place";
import { stubCore } from "./stubCore";
import { WorkspaceKind } from "./workspaceKind";
import { WorkspaceDefault } from "./WorkspaceDefault";

afterEach(cleanup);

const open = async (over: Partial<Core> = {}) => {
  const setWorkspaceDefault = vi.fn<Core["setWorkspaceDefault"]>(
    async (kind) => ({ kind, restarts: [] }),
  );
  const core = stubCore({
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

  await pick("container");

  expect(screen.getByRole("status").textContent).toBe(
    "2 bots restart for this, each after its current task.",
  );
  expect(setWorkspaceDefault).not.toHaveBeenCalled();
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Change default" }));
  });

  expect(setWorkspaceDefault).toHaveBeenCalledWith("container");
  expect(screen.queryByRole("status")).toBeNull();
  expect(select().value).toBe("container");
});

test("keeps nothing where the person cancels", async () => {
  const setWorkspaceDefault = await open();

  await pick("mvmd");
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

  await pick("container");

  expect(screen.getByRole("status").textContent).toBe(
    "No bot restarts for this.",
  );
});

test("marks the kinds this PC cannot run and does not offer them", async () => {
  await open({
    workspaceKinds: async () => [
      { kind: WorkspaceKind.KindHostSandbox, ready: true, message: "" },
      { kind: WorkspaceKind.KindContainer, ready: true, message: "" },
      { kind: WorkspaceKind.KindMvmd, ready: false, message: "no KVM" },
    ],
  });

  const mvmd = screen
    .getAllByRole<HTMLOptionElement>("option")
    .find((option) => option.value === "mvmd")!;
  expect(mvmd.disabled).toBe(true);
  expect(mvmd.textContent).toBe(
    "MicroVM (mvmd) (this PC can’t run it: no KVM)",
  );
});

test("says why the default was not changed", async () => {
  await open({
    setWorkspaceDefault: async () => {
      throw new Error("kai: down");
    },
  });

  await pick("container");
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Change default" }));
  });

  expect(screen.getByRole("alert").textContent).toContain("kai: down");
});
