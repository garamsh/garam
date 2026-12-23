import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { CanvasBody } from "./CoworkDesk";
import type { LiveState } from "./liveEditor";
import { fakeCowork } from "./stubCowork";

// The editor draws with a library jsdom cannot load.
vi.mock("./CanvasEditor", () => ({ CanvasEditor: () => null }));

afterEach(cleanup);

test("says a live edit the platform goes on refusing is not saved", async () => {
  let tell: (state: LiveState) => void = () => {};
  let heard = false;
  const cowork = fakeCowork([]);
  cowork.node = async () => ({ body: "", version: 1 }) as never;
  cowork.live = async () => ({
    text: () => "",
    replace: () => {},
    onRemote: () => () => {},
    onState: (handler) => {
      tell = handler;
      heard = true;
      return () => {};
    },
    close: async () => {},
    leave: async () => {},
  });
  render(
    <CanvasBody cowork={cowork} id="c" readOnly={false} changed={() => {}} />,
  );

  fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
  await screen.findByRole("button", { name: "Done" });
  // The screen listens from an effect, which can run after the button is
  // drawn; a state told before that reaches nobody.
  await vi.waitFor(() => expect(heard).toBe(true));
  act(() => tell("unsaved"));
  expect(screen.getByText(/Not saved: the server refuses/)).toBeTruthy();

  act(() => tell("live"));
  expect(screen.queryByText(/Not saved/)).toBeNull();
});
