import { HeldFor } from "@garam/design/hooks/use-held";
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, test } from "vitest";

import { Permissions } from "./Permissions";
import { forgetReads } from "./useRead";

afterEach(cleanup);
afterEach(forgetReads);

const rule = {
  id: "r1",
  name: "Members may read",
  kind: "permit",
  version: 1,
  status: "active",
  managedBy: "",
};

type Core = Parameters<typeof Permissions>[0]["core"];

const answering: Core = {
  policies: async () => [rule] as never,
  checkPermissions: async () => [],
};
const never = () => new Promise<never>(() => {});
const silent: Core = { policies: never, checkPermissions: never };

const drawn = (core: Core, account = "ann") => (
  <HeldFor account={account}>
    <Permissions core={core} org="acme" />
  </HeldFor>
);

// Shows the screen until it has read, then leaves it.
async function readOnce() {
  const shown = render(drawn(answering));
  await screen.findByText(rule.name);
  shown.unmount();
}

describe("the permissions screen come back to", () => {
  test("shows what was read before the core answers again", async () => {
    await readOnce();

    render(drawn(silent));

    expect(screen.getByText(rule.name)).toBeTruthy();
  });

  test("shows another account nothing of it", async () => {
    await readOnce();

    render(drawn(silent, "ben"));

    expect(screen.queryByText(rule.name)).toBeNull();
  });

  test("shows nothing of it after a signing out", async () => {
    await readOnce();

    forgetReads();
    render(drawn(silent));

    expect(screen.queryByText(rule.name)).toBeNull();
  });

  test("drops it where the read is refused", async () => {
    await readOnce();
    const refused: Core = {
      policies: () => Promise.reject(new Error("forbidden")),
      checkPermissions: never,
    };

    const shown = render(drawn(refused));
    await act(async () => {});
    expect(screen.queryByText(rule.name)).toBeNull();
    shown.unmount();
    render(drawn(silent));

    expect(screen.queryByText(rule.name)).toBeNull();
  });
});
