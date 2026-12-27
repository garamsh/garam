import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { BotScreen } from "./BotScreen";
import type { Core, ScreenTarget } from "../core/place";

afterEach(cleanup);

// A daemon fake: holds the target as take over and hand back say, and
// gives a watch one frame.
function daemon() {
  const target: ScreenTarget = {
    target: "browser",
    state: "ready",
    held: false,
  };
  const stop = vi.fn();
  const core = {
    screenTargets: vi.fn(async () => [{ ...target }]),
    takeOver: vi.fn(async () => {
      target.held = true;
    }),
    handBack: vi.fn(async () => {
      target.held = false;
    }),
    screenInput: vi.fn(async () => {}),
    clearProfile: vi.fn(async () => {}),
    watchScreen: vi.fn(
      async (_bot: string, _target: string, frame: (png: string) => void) => {
        frame("data:image/png;base64,AAAA");
        return stop;
      },
    ),
  } satisfies Pick<
    Core,
    | "screenTargets"
    | "takeOver"
    | "handBack"
    | "screenInput"
    | "clearProfile"
    | "watchScreen"
  >;
  return { core, stop };
}

test("shows the frames of a watch and stops the watch", async () => {
  const { core, stop } = daemon();
  render(<BotScreen core={core} bot="mira" />);

  fireEvent.click(await screen.findByRole("button", { name: "Watch" }));

  const frame = await screen.findByRole("img", {
    name: "The screen of browser",
  });
  expect(frame.getAttribute("src")).toBe("data:image/png;base64,AAAA");
  fireEvent.click(screen.getByRole("button", { name: "Stop watching" }));
  expect(stop).toHaveBeenCalledOnce();
});

test("takes over and hands back, and says a sign-in made while holding becomes the bot's", async () => {
  const { core } = daemon();
  render(<BotScreen core={core} bot="mira" />);

  fireEvent.click(await screen.findByRole("button", { name: "Take over" }));

  expect(await screen.findByText("You hold it")).toBeDefined();
  expect(
    screen.getByText(
      "A sign-in you make while you hold the screen becomes the bot’s.",
    ),
  ).toBeDefined();
  expect(core.takeOver).toHaveBeenCalledWith("mira", "browser");
  fireEvent.click(screen.getByRole("button", { name: "Hand back" }));
  await waitFor(() => expect(screen.queryByText("You hold it")).toBeNull());
  expect(core.handBack).toHaveBeenCalledWith("mira", "browser");
  expect(screen.getByRole("button", { name: "Take over" })).toBeDefined();
});

test("sends the text typed while holding, and none while the bot has the screen", async () => {
  const { core } = daemon();
  render(<BotScreen core={core} bot="mira" />);
  await screen.findByRole("button", { name: "Take over" });
  expect(screen.queryByLabelText("Text to type")).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Take over" }));
  fireEvent.change(await screen.findByLabelText("Text to type"), {
    target: { value: "hello" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));

  await waitFor(() =>
    expect(core.screenInput).toHaveBeenCalledWith("mira", "browser", {
      type: "text",
      text: "hello",
    }),
  );
});

test("asks before it clears the profile, and clears nothing when kept", async () => {
  const { core } = daemon();
  render(<BotScreen core={core} bot="mira" />);

  fireEvent.click(await screen.findByRole("button", { name: "Clear profile" }));
  expect(core.clearProfile).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Keep" }));
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(core.clearProfile).not.toHaveBeenCalled();
});

test("clears the profile once confirmed and says why a refusal came", async () => {
  const { core } = daemon();
  render(<BotScreen core={core} bot="mira" />);

  fireEvent.click(await screen.findByRole("button", { name: "Clear profile" }));
  fireEvent.click(screen.getByRole("button", { name: "Clear" }));
  expect(await screen.findByRole("status")).toBeDefined();
  expect(core.clearProfile).toHaveBeenCalledWith("mira", "browser");

  core.clearProfile.mockRejectedValueOnce(new Error("the bot holds a task"));
  fireEvent.click(screen.getByRole("button", { name: "Clear profile" }));
  fireEvent.click(screen.getByRole("button", { name: "Clear" }));
  expect((await screen.findByRole("alert")).textContent).toContain(
    "the bot holds a task",
  );
});

test("hides what is typed where the person says it is a password", async () => {
  const { core } = daemon();
  render(<BotScreen core={core} bot="mira" />);
  fireEvent.click(await screen.findByRole("button", { name: "Take over" }));
  const field = await screen.findByLabelText("Text to type");
  expect(field.getAttribute("type")).toBe("text");

  fireEvent.click(screen.getByLabelText("Hide what I type (a password)"));

  expect(field.getAttribute("type")).toBe("password");
});

test("draws no part for a bot with no browser target", async () => {
  const { core } = daemon();
  core.screenTargets.mockResolvedValue([]);
  render(<BotScreen core={core} bot="mira" />);

  await waitFor(() => expect(core.screenTargets).toHaveBeenCalled());
  expect(screen.queryByRole("region", { name: "Screen" })).toBeNull();
});
