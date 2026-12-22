import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { env, makePage } from "../../../testing/cowork";
import { commentEnv, makeThread } from "../../../testing/cowork-comments";
import { CoworkProvider } from "../../env/env";
import type { Page } from "../../port/model";
import { useComments } from "../use-comments";

describe("the conversations of the page shown", () => {
  it("stay its own where a page left before asks for its again", async () => {
    const comments = commentEnv();
    comments.port.listComments.mockImplementation(async (page) => ({
      threads: [makeThread(`of-${page}`, "Said")],
      comments: [],
      version: 1,
      revision: 1,
    }));
    const { result, rerender } = renderHook(
      ({ page }: { page: Page }) => useComments(page),
      {
        initialProps: { page: makePage("one") },
        wrapper: ({ children }) => (
          <CoworkProvider env={{ ...env, signedIn: undefined, comments }}>
            {children}
          </CoworkProvider>
        ),
      },
    );
    await waitFor(() => expect(result.current.read?.page).toBe("one"));
    const rereadOne = result.current.reread;
    rerender({ page: makePage("two") });
    await waitFor(() => expect(result.current.read?.page).toBe("two"));
    // A comment sent on the first page is answered now.
    await act(() => rereadOne());
    expect(result.current.read?.threads[0].id).toBe("of-two");
  });
});
