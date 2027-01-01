import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { type Platform, PlatformProvider, useBotsHere } from "./platform";

afterEach(cleanup);

const NOT_READY: Platform = { os: "darwin", botsHere: false, noBots: "notYet" };
const READY: Platform = { os: "darwin", botsHere: true, noBots: "" };

function Here() {
  return <p>{useBotsHere() ? "bots here" : "no bots"}</p>;
}

test("a Mac's screen follows from not ready to ready to removed by itself", async () => {
  let now = NOT_READY;
  const listening = new Set<() => void>();
  const source = {
    platform: async () => now,
    onPlatformChanged: (changed: () => void) => {
      listening.add(changed);
      return () => void listening.delete(changed);
    },
  };
  const change = (to: Platform) =>
    act(async () => {
      now = to;
      for (const changed of listening) changed();
    });
  const { unmount } = render(
    <PlatformProvider source={source} first={NOT_READY}>
      <Here />
    </PlatformProvider>,
  );
  expect(screen.getByText("no bots")).toBeTruthy();

  await change(READY);
  expect(screen.getByText("bots here")).toBeTruthy();
  await change(NOT_READY);
  expect(screen.getByText("no bots")).toBeTruthy();

  unmount();
  expect(listening.size).toBe(0);
});

test("a change before the screen listened is not missed", async () => {
  const source = {
    platform: async () => READY,
    onPlatformChanged: () => () => {},
  };
  await act(async () => {
    render(
      <PlatformProvider source={source} first={NOT_READY}>
        <Here />
      </PlatformProvider>,
    );
  });
  expect(screen.getByText("bots here")).toBeTruthy();
});
