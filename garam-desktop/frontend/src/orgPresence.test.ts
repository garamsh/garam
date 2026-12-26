import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { useOrgPresence } from "./orgPresence";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

test("forgets how an organization stands once it was not read for too long", async () => {
  vi.useFakeTimers();
  const presence = vi
    .fn()
    .mockResolvedValueOnce([{ who: "grn:acme/iam/bot/kai", status: "online" }])
    .mockRejectedValue(new Error("down"));
  const core = { presence };
  const { result } = renderHook(() => useOrgPresence(core, "acme", 30_000));

  await act(() => vi.advanceTimersByTimeAsync(60_000));
  expect(result.current.has("acme")).toBe(true);

  await act(() => vi.advanceTimersByTimeAsync(31_000));
  expect(result.current.has("acme")).toBe(false);
});

test("forgets it too where another organization has been asked about since", async () => {
  vi.useFakeTimers();
  const presence = vi
    .fn()
    .mockResolvedValueOnce([{ who: "grn:acme/iam/bot/kai", status: "online" }])
    .mockRejectedValue(new Error("down"));
  const core = { presence };
  const { result, rerender } = renderHook(
    (orgs: string) => useOrgPresence(core, orgs, 30_000),
    { initialProps: "acme" },
  );

  await act(() => vi.advanceTimersByTimeAsync(10_000));
  rerender("acme globex");
  await act(() => vi.advanceTimersByTimeAsync(81_000));

  expect(result.current.has("acme")).toBe(false);
});
