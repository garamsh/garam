import { handsFull } from "@garam/design/hooks/use-handed";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { countWrites, NOT_WRITES } from "./countWrites";
import type { Calls } from "./place";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

// A core each of whose calls answers once `done` or `failed` is called.
function slow() {
  let done = () => {};
  let failed = () => {};
  const call = () =>
    new Promise<void>((yes, no) => {
      done = yes;
      failed = () => no(new Error("refused"));
    });
  const space = { people: call, postRoomMessage: call, pages: { get: call } };
  const calls = {
    participants: call,
    createBot: call,
    onDaemonChanged: () => () => {},
    prepareChange: call,
    coworkSpace: () => space,
    tasks: { cards: call, startBot: call },
  };
  return {
    core: countWrites(
      calls as unknown as Calls,
      NOT_WRITES,
    ) as unknown as typeof calls,
    done: () => done(),
    failed: () => failed(),
  };
}

const settled = () => vi.advanceTimersByTimeAsync(100);

test("a write is in hand until it is answered, wherever the screen sends it", async () => {
  const { core, done, failed } = slow();
  for (const write of [
    core.createBot,
    core.coworkSpace().postRoomMessage,
    core.tasks.startBot,
  ]) {
    void write();
    expect(handsFull()).toBe(true);
    done();
    await settled();
    expect(handsFull()).toBe(false);

    const asked = write();
    failed();
    await expect(asked).rejects.toThrow("refused");
    // The screen that asked has yet to draw it.
    expect(handsFull()).toBe(true);
    await settled();
    expect(handsFull()).toBe(false);
  }
});

test("a read, the change itself and what listens are not in hand", () => {
  const { core } = slow();
  void core.participants();
  void core.coworkSpace().people();
  void core.coworkSpace().pages.get();
  void core.tasks.cards();
  void core.prepareChange();
  expect(core.onDaemonChanged()).toBeTypeOf("function");
  expect(handsFull()).toBe(false);
});

test("a space asked for again is the same one", () => {
  const { core } = slow();
  expect(core.coworkSpace()).toBe(core.coworkSpace());
});

test("a read and a write of a server not reached are both told in words", async () => {
  vi.spyOn(console, "warn").mockImplementation(() => {});
  const fail = () => Promise.reject(new Error("dial tcp 192.0.2.1:443: x"));
  const core = countWrites(
    { participants: fail, createBot: fail } as unknown as Calls,
    NOT_WRITES,
  ) as unknown as { participants: typeof fail; createBot: typeof fail };

  for (const call of [core.participants, core.createBot])
    await expect(call()).rejects.toThrow("Couldn’t reach the server.");
});
