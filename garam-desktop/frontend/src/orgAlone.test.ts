import { cleanup, renderHook, waitFor } from "@testing-library/react";
import { act, useCallback } from "react";
import { afterEach, expect, test } from "vitest";

import { useOrgsAlone } from "./orgAlone";

afterEach(cleanup);

test("keeps the organizations that answer where another read alone fails", async () => {
  const { result } = renderHook(() =>
    useOrgsAlone(
      useCallback(async (org: string) => {
        if (org === "bolt") throw new Error("down");
        return org;
      }, []),
    ),
  );

  act(() => result.current.retry("bolt"));
  act(() => result.current.retry("acme"));

  await waitFor(() => expect(result.current.parts).toEqual(["acme"]));
});
