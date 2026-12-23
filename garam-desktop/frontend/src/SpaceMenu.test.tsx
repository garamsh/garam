import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { AccountsState } from "./place";
import { AccountsProvider } from "./SignIns";
import { SpaceMenu } from "./SpaceMenu";
import { stubCore } from "./stubCore";

afterEach(cleanup);

// The menu over a place whose Claude Code account has these fields.
async function show(over: {
  signIn?: "needed";
  waitingBots?: string[];
}): Promise<HTMLElement> {
  const nothing = () => {};
  const core = stubCore({
    listAccounts: async () => ({
      state: AccountsState.AccountsRead,
      accounts: [
        {
          id: "default",
          label: "sam@example.com",
          kind: "subscription",
          state: "ready",
          ...over,
        },
      ],
      detail: "",
    }),
  });
  render(
    <AccountsProvider core={core}>
      <SpaceMenu
        orgs={[]}
        choose={nothing}
        join={nothing}
        home={nothing}
        homeCurrent={false}
        items={[]}
        administers={false}
        open={false}
        fold={nothing}
        pick={nothing}
        waiting={0}
        yours={0}
        unread={0}
        search={nothing}
        account={null}
        storeCurrent={false}
        settings={nothing}
        settingsCurrent={false}
      />
    </AccountsProvider>,
  );
  await act(async () => {});
  return screen.getByRole("button", { name: /^Settings/ });
}

test("marks the gear while a bot waits for a sign-in", async () => {
  const gear = await show({ signIn: "needed", waitingBots: ["jin"] });

  expect(gear.getAttribute("aria-label")).toBe("Settings · sign-in needed");
  expect(gear.querySelector("span[aria-hidden]")).not.toBeNull();
});

// The control: an account no bot waits for leaves the gear unmarked.
test("leaves the gear unmarked where no bot waits", async () => {
  const gear = await show({ signIn: "needed" });

  expect(gear.getAttribute("aria-label")).toBe("Settings");
  expect(gear.querySelector("span[aria-hidden]")).toBeNull();
});
