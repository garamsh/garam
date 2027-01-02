// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import type { Work } from "@garam/design/chat/work";
import { WorkName } from "@garam/design/chat/work-rows";
import type { Say } from "@garam/design/chat/words";
import { afterEach, expect, test } from "vitest";

afterEach(cleanup);

// Each word says its own key, so what was asked for is read off.
const say: Say = (word) => word;

const work = (state: Work["state"], name?: string): Work => ({
  id: "w",
  name,
  state,
  startedAt: "2027-01-02T00:00:00Z",
});

test.each([
  ["running", "work.working"],
  ["waiting", "work.waiting"],
  ["done", "work.done"],
  ["failed", "work.failed"],
  ["stopped", "work.stopped"],
] as const)("a %s work with no name is called %s", (state, word) => {
  const { container } = render(<WorkName work={work(state)} say={say} />);

  expect(container.lastElementChild?.textContent).toBe(word);
});

test("a named work is called by its name however it stands", () => {
  render(<WorkName work={work("done", "Fix the menu")} say={say} />);

  expect(screen.getByText("Fix the menu")).toBeDefined();
});
