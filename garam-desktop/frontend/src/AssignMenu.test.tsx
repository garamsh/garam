import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { type AssignBot, AssignMenu } from "./AssignMenu";

// The command list watches its size and scrolls to the row at hand;
// jsdom lays nothing out, so neither does anything.
vi.stubGlobal(
  "ResizeObserver",
  class {
    observe() {}
    unobserve() {}
    disconnect() {}
  },
);
Element.prototype.scrollIntoView = () => {};

afterEach(cleanup);

const bots: AssignBot[] = [
  {
    id: "codex",
    name: "Naru",
    line: "Scripts",
    status: "online",
    unavailable: { why: "engine", engine: "Codex" },
  },
  { id: "loa", name: "Loa", line: "Schedules", status: "offline" },
  { id: "haru", name: "Haru", line: "Releases", status: "working" },
];

function open(props: Partial<Parameters<typeof AssignMenu>[0]> = {}) {
  const done = { pick: vi.fn(), release: vi.fn(), newBot: vi.fn() };
  render(<AssignMenu bots={bots} {...done} {...props} />);
  fireEvent.click(screen.getByRole("button", { expanded: false }));
  return done;
}

const rows = () => screen.getAllByRole("option");

test("lists the bots that can be picked first and says what one may do", () => {
  open();
  expect(rows().map((row) => row.textContent)).toEqual([
    "LoaSchedules",
    "HaruReleases",
    "NaruCodex bots can’t take this yet",
  ]);
  expect(
    screen.getByText(
      "It reads and writes documents. It doesn’t use this bot’s memory.",
    ),
  ).toBeTruthy();
  expect(screen.queryByText("Take it back")).toBeNull();
});

test("gives the task to the bot picked, and to none that cannot be", () => {
  const done = open();
  fireEvent.click(rows()[2]);
  expect(done.pick).not.toHaveBeenCalled();
  // A bot whose PC is off can be picked.
  fireEvent.click(rows()[0]);
  expect(done.pick).toHaveBeenCalledExactlyOnceWith("loa");
  expect(screen.queryByRole("option")).toBeNull();
});

test("says why a switched-off bot cannot be picked", () => {
  open({ bots: [{ ...bots[1], unavailable: { why: "off" } }] });
  expect(rows()[0].getAttribute("aria-disabled")).toBe("true");
  expect(rows()[0].textContent).toContain("Switched off");
});

test("shows the bot that has the task, and takes it back", () => {
  const done = open({ given: "haru" });
  expect(screen.getByRole("button", { name: "Given to Haru" })).toBeTruthy();
  fireEvent.click(rows()[1]);
  expect(done.pick).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Given to Haru" }));
  fireEvent.click(screen.getByText("Take it back"));
  expect(done.release).toHaveBeenCalledOnce();
});

test("offers to create a bot where the person has none", () => {
  const done = open({ bots: [] });
  expect(screen.getByText("You have no bot yet")).toBeTruthy();
  fireEvent.click(screen.getByText("Create a bot"));
  expect(done.newBot).toHaveBeenCalledOnce();
});

test("cannot be pressed where the organization does not allow it", () => {
  render(
    <AssignMenu
      bots={bots}
      blocked
      pick={vi.fn()}
      release={vi.fn()}
      newBot={vi.fn()}
    />,
  );
  expect(screen.getByRole<HTMLButtonElement>("button").disabled).toBe(true);
  expect(
    screen.getByText("You can’t give tasks to your bot in this organization"),
  ).toBeTruthy();
});
