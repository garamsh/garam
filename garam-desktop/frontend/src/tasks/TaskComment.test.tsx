// @vitest-environment jsdom
import { TaskPagesProvider } from "@garam/design/task-pages/env";
import { CommentRow } from "@garam/design/task-pages/comment";
import {
  cleanup,
  fireEvent,
  render,
  renderHook,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type { CoworkSpace } from "../core/coworkCore";
import { LinkOpener } from "../lib/linkOpener";
import { useTaskPagesEnv } from "./useTaskPagesEnv";

afterEach(cleanup);

const written = [
  "**done** by @jin",
  "",
  "1. first",
  "2. second",
  "",
  "![a chart](https://elsewhere.example/chart.png)",
  '<img src="https://elsewhere.example/raw.png">',
  "[our bank](https://elsewhere.example/a) `a@b`",
].join("\n");

const row = (opened: (url: string) => void, bot: boolean) => {
  const { result } = renderHook(() => useTaskPagesEnv({} as CoworkSpace, ""));
  return render(
    <LinkOpener.Provider value={opened}>
      <TaskPagesProvider env={result.current.env}>
        <CommentRow
          comment={{
            id: "c",
            by: { id: "jin", name: "Jin", bot },
            at: "2026-12-20T09:00:00Z",
            body: written,
            mine: false,
            deletable: false,
          }}
          edit={async () => {}}
          remove={async () => {}}
          changed={() => {}}
        />
      </TaskPagesProvider>
    </LinkOpener.Provider>,
  );
};

test.each([
  ["a bot", true],
  ["a person", false],
])("draws the comment of %s as Markdown that loads nothing", (_, bot) => {
  const opened = vi.fn();
  const drawn = row(opened, bot).container;

  expect(screen.getByText("done").closest("strong")).toBeTruthy();
  expect(drawn.querySelectorAll("ol > li")).toHaveLength(2);
  expect(
    drawn.querySelector("img[src*='elsewhere'], iframe, video, audio"),
  ).toBeNull();
  expect(screen.getByText("@jin").className).toContain("text-brand");
  expect(screen.getByText("a@b").closest(".text-brand")).toBeNull();
  const link = screen.getByRole("link", { name: "our bank" });
  expect(link.getAttribute("title")).toBe("https://elsewhere.example/a");
  expect(fireEvent.click(link)).toBe(false);
  expect(opened.mock.calls).toEqual([["https://elsewhere.example/a"]]);
});
