import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type { Core } from "../core/place";
import { stubCore } from "../testing/stubCore";
import { settingsScreens } from "./Settings";
import { useRemoteBuilt } from "../lib/useRemoteBuilt";

afterEach(cleanup);

const built = (answer: () => Promise<boolean>): Core => ({
  ...stubCore({}),
  remote: {
    ...(stubCore({}).remote as NonNullable<Core["remote"]>),
    built: answer,
  },
});

test("offers the devices screen only where the core has remote use", async () => {
  const has = built(async () => true);
  const yes = renderHook(() => useRemoteBuilt(has));
  await waitFor(() => expect(yes.result.current).toBe(true));
  expect(settingsScreens(undefined, undefined, false, true)).toContain(
    "devices",
  );

  // What a release build answers: it binds no such service.
  const refused = vi.fn(async (): Promise<boolean> => {
    throw new Error("unknown bound method");
  });
  const without = built(refused);
  const no = renderHook(() => useRemoteBuilt(without));
  await waitFor(() => expect(refused).toHaveBeenCalled());
  // Read only once the refusal was taken.
  await act(async () => {
    await refused.mock.results[0]?.value.catch(() => {});
  });
  expect(no.result.current).toBe(false);
  expect(settingsScreens(undefined, undefined)).not.toContain("devices");
});
