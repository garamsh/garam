import { render } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { PlatformContext, LINUX } from "../lib/platform";
import { stubCore } from "../testing/stubCore";
import { CloseGuard } from "./CloseGuard";

function shown(os: string) {
  let listening: (() => void) | undefined;
  const closingUnwritten = vi.fn(async () => {});
  const core = stubCore({
    onClosing: (_, heard) => {
      listening = heard;
      return () => {};
    },
    closingUnwritten,
  });
  const view = render(
    <PlatformContext value={{ ...LINUX, os }}>
      <CloseGuard core={core} />
    </PlatformContext>,
  );
  return { closingUnwritten, listening: () => listening?.(), view };
}

describe("what a Mac's core is told of unwritten writing", () => {
  it("is told once the core listens, and not before", () => {
    const { closingUnwritten, listening, view } = shown("darwin");
    expect(closingUnwritten).not.toHaveBeenCalled();
    listening();
    expect(closingUnwritten).toHaveBeenCalledWith(expect.any(Number), false);
    view.unmount();
  });

  it("is not told elsewhere", () => {
    for (const os of ["linux", "windows"]) {
      const { closingUnwritten, listening, view } = shown(os);
      listening();
      expect(closingUnwritten).not.toHaveBeenCalled();
      view.unmount();
    }
  });
});
