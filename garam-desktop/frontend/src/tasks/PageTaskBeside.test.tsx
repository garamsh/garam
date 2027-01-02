// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type { CoworkCore } from "../core/coworkCore";
import type { WorkTaskCalls } from "../core/workTasks";
import { PageTasksFrame } from "./PageTasksFrame";

afterEach(cleanup);

// A task opened beside the page leaves the page as it was.
test("a task opens beside the page", () => {
  const core = {
    tasks: {},
    coworkSpace: () => ({ taskPeople: async () => [] }),
  } as unknown as CoworkCore;
  const calls = {
    get: () => new Promise(() => {}),
  } as unknown as WorkTaskCalls;
  const open = vi.fn();
  render(
    <PageTasksFrame
      core={core}
      space="acme"
      spaceName="Acme"
      pages={{ getPage: async () => ({ title: "" }) } as never}
      titleOf={() => undefined}
      openPage={() => {}}
      open={open}
      sidePane
      calls={calls}
    >
      {(tasks) => (
        <>
          <input aria-label="page" />
          <button type="button" onClick={() => tasks?.open("t1")}>
            line
          </button>
        </>
      )}
    </PageTasksFrame>,
  );
  const box = screen.getByLabelText("page");
  fireEvent.click(screen.getByRole("button", { name: "line" }));
  expect(screen.getByRole("complementary")).toBeTruthy();
  expect(open).not.toHaveBeenCalled();
  expect(screen.getByLabelText("page")).toBe(box);
});
