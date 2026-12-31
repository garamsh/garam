import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type { Core } from "../core/place";
import { stubCore } from "../testing/stubCore";
import { settingsScreens } from "./Settings";
import {
  OFFER_ASKED_EVERY_MS,
  useRemoteOffered,
} from "../lib/useRemoteOffered";

afterEach(cleanup);

type Remote = NonNullable<Core["remote"]>;

const remoteThat = (
  offered: () => Promise<boolean>,
  onAccount?: Remote["onAccount"],
): Remote => ({
  ...(stubCore({}).remote as Remote),
  offered,
  ...(onAccount && { onAccount }),
});

test("offers the devices screen only where garam offers remote use", async () => {
  const has = remoteThat(async () => true);
  const yes = renderHook(() => useRemoteOffered(has));
  await waitFor(() => expect(yes.result.current).toBe(true));
  expect(settingsScreens(undefined, true)).toContain("devices");

  // What a system without remote use answers: it binds no such service.
  const refused = vi.fn(async (): Promise<boolean> => {
    throw new Error("unknown bound method");
  });
  const without = remoteThat(refused);
  const no = renderHook(() => useRemoteOffered(without));
  await waitFor(() => expect(refused).toHaveBeenCalled());
  // Read only once the refusal was taken.
  await act(async () => {
    await refused.mock.results[0]?.value.catch(() => {});
  });
  expect(no.result.current).toBe(false);
  expect(settingsScreens(undefined)).not.toContain("devices");
});

test("remote use is closed as the account changes, and an answer about the one before says nothing", async () => {
  const answers: ((yes: boolean) => void)[] = [];
  let change = () => {};
  const remote = remoteThat(
    () => new Promise<boolean>((answer) => answers.push(answer)),
    (then) => {
      change = then;
      return () => {};
    },
  );
  const hook = renderHook(() => useRemoteOffered(remote));
  expect(hook.result.current).toBeUndefined();
  await act(async () => answers[0]?.(true));
  expect(hook.result.current).toBe(true);

  await act(async () => change());
  expect(hook.result.current).toBe(false);
  await act(async () => change());
  // The answer about the account between the two comes late.
  await act(async () => answers[1]?.(true));
  expect(hook.result.current).toBe(false);
  await act(async () => answers[2]?.(true));
  expect(hook.result.current).toBe(true);
});

test("garam is asked again as time passes whether it offers remote use", async () => {
  vi.useFakeTimers();
  try {
    let yes = false;
    const remote = remoteThat(async () => yes);
    const hook = renderHook(() => useRemoteOffered(remote));
    await act(async () => {});
    expect(hook.result.current).toBe(false);

    yes = true;
    await act(() => vi.advanceTimersByTimeAsync(OFFER_ASKED_EVERY_MS));
    expect(hook.result.current).toBe(true);
    yes = false;
    await act(() => vi.advanceTimersByTimeAsync(OFFER_ASKED_EVERY_MS));
    expect(hook.result.current).toBe(false);
  } finally {
    vi.useRealTimers();
  }
});

test("every screen that reads the offer shares one question", async () => {
  const offered = vi.fn(async () => true);
  const remote = remoteThat(offered);
  const one = renderHook(() => useRemoteOffered(remote));
  const other = renderHook(() => useRemoteOffered(remote));
  await act(async () => {});

  expect([one.result.current, other.result.current]).toEqual([true, true]);
  expect(offered).toHaveBeenCalledTimes(1);
  one.unmount();
  other.unmount();
});
