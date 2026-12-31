import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";

import { KeyringNotice } from "./KeyringNotice";
import { LINUX, PlatformContext } from "../lib/platform";
import { stubCore } from "../testing/stubCore";

afterEach(cleanup);

it.each([
  ["linux", true],
  ["darwin", true],
  ["windows", false],
])("asks to unlock a keyring on %s: %s", (os, asks) => {
  render(
    <PlatformContext.Provider value={{ ...LINUX, os }}>
      <KeyringNotice core={stubCore()} done={() => {}} />
    </PlatformContext.Provider>,
  );
  expect(screen.queryByRole("button") !== null).toBe(asks);
});
