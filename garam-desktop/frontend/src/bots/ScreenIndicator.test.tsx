import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type { Core, ScreenActivity } from "../core/place";
import { ScreenIndicator } from "./ScreenIndicator";

afterEach(cleanup);

const operating: ScreenActivity = {
  bot: "mira",
  target: "browser",
  running: true,
  held: false,
  watched: false,
};

function core(active: ScreenActivity[]) {
  return {
    screenActivity: vi.fn(async () => active),
    stopScreens: vi.fn(async () => {}),
  } satisfies Pick<Core, "screenActivity" | "stopScreens">;
}

test("shows nothing while no screen is operated, held or watched", async () => {
  const c = core([]);
  const { container } = render(<ScreenIndicator core={c} />);
  await waitFor(() => expect(c.screenActivity).toHaveBeenCalled());

  expect(container.textContent).toBe("");
});

test("says a bot operates a screen and stops it with one press", async () => {
  const c = core([operating]);
  render(<ScreenIndicator core={c} />);

  expect((await screen.findByRole("status")).textContent).toContain(
    "mira is operating a screen on this PC",
  );
  fireEvent.click(screen.getByRole("button", { name: "Stop the bots" }));

  await waitFor(() => expect(c.stopScreens).toHaveBeenCalledOnce());
});

test("stops with the key from anywhere in the app, and with it only while a bot operates", async () => {
  const c = core([operating]);
  render(<ScreenIndicator core={c} />);
  await screen.findByRole("status");

  fireEvent.keyDown(window, { code: "Period", ctrlKey: true, shiftKey: true });

  await waitFor(() => expect(c.stopScreens).toHaveBeenCalledOnce());
  cleanup();
  const idle = core([{ ...operating, running: false, watched: true }]);
  render(<ScreenIndicator core={idle} />);
  expect((await screen.findByRole("status")).textContent).toContain(
    "You are watching the screen of mira",
  );
  fireEvent.keyDown(window, { code: "Period", ctrlKey: true, shiftKey: true });
  expect(idle.stopScreens).not.toHaveBeenCalled();
  expect(screen.queryByRole("button", { name: "Stop the bots" })).toBeNull();
});

test("takes the key from the moment the mark is shown", async () => {
  const c = core([operating]);
  // Pressed as the mark reaches the document, before anything React runs
  // later.
  const shown = new MutationObserver(() => {
    if (!document.querySelector('[role="status"]')) return;
    shown.disconnect();
    window.dispatchEvent(
      new KeyboardEvent("keydown", {
        code: "Period",
        ctrlKey: true,
        shiftKey: true,
      }),
    );
  });
  shown.observe(document.body, { childList: true, subtree: true });
  render(<ScreenIndicator core={c} />);

  await waitFor(() => expect(c.stopScreens).toHaveBeenCalledOnce());
});

test("says why a stop failed", async () => {
  const c = core([operating]);
  c.stopScreens.mockRejectedValueOnce(new Error("the daemon is gone"));
  render(<ScreenIndicator core={c} />);

  fireEvent.click(await screen.findByRole("button", { name: "Stop the bots" }));

  expect((await screen.findByRole("alert")).textContent).toContain(
    "the daemon is gone",
  );
});
