import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";

import { BotIsolationSetting } from "./BotIsolationSetting";
import { SwitchOutcome } from "../core/place";
import { stubCore } from "../testing/stubCore";

afterEach(cleanup);

const daemon = (unisolated: string[]) => async () => {
  const listing = await stubCore().daemonStatus();
  return { ...listing, status: { ...listing.status!, unisolated } };
};

const setting = (core: ReturnType<typeof stubCore>) =>
  render(<BotIsolationSetting core={core} bot="p1" called="Ada" />);

const toggle = () => screen.findByRole("switch", { name: "Isolation" });
const act = () => screen.findByRole("button", { name: "Turn off isolation" });

test("an isolated bot's setting names the others that can see its files", async () => {
  setting(
    stubCore({
      daemonStatus: daemon(["p2"]),
      participants: async () => [
        { id: "p2", name: "Ben" } as Awaited<
          ReturnType<ReturnType<typeof stubCore>["participants"]>
        >[number],
      ],
    }),
  );

  expect(
    await screen.findByText(
      "Ben on this PC runs without isolation and can see Ada's files.",
    ),
  ).toBeTruthy();
});

test("a bot registered with an organization has its switch locked", async () => {
  setting(
    stubCore({
      daemonStatus: daemon([]),
      previewIsolationOff: async () => ({
        outcome: SwitchOutcome.SwitchNotAllowed,
        detail: "registered",
      }),
    }),
  );

  const found = await toggle();
  await vi.waitFor(() => expect(found.getAttribute("disabled")).not.toBeNull());
});

test("isolation is turned off from its own screen, asking once", async () => {
  const turnIsolationOff = vi.fn(async () => ({
    outcome: SwitchOutcome.Switched,
  }));
  setting(stubCore({ daemonStatus: daemon([]), turnIsolationOff }));
  const user = userEvent.setup();

  await vi.waitFor(async () =>
    expect((await toggle()).getAttribute("disabled")).toBeNull(),
  );
  await user.click(await toggle());
  const button = await act();
  await vi.waitFor(() => expect(button.getAttribute("disabled")).toBeNull());
  await user.click(button);

  expect(turnIsolationOff).toHaveBeenCalledExactlyOnceWith("p1", false);
});

test("a bot at work is stopped only on the owner's word", async () => {
  const turnIsolationOff = vi.fn(async () => ({
    outcome: SwitchOutcome.Switched,
  }));
  setting(
    stubCore({
      daemonStatus: daemon([]),
      previewIsolationOff: async () => ({
        outcome: SwitchOutcome.SwitchBusy,
      }),
      turnIsolationOff,
    }),
  );
  const user = userEvent.setup();

  await vi.waitFor(async () =>
    expect((await toggle()).getAttribute("disabled")).toBeNull(),
  );
  await user.click(await toggle());
  const button = await act();
  await vi.waitFor(() => expect(button.getAttribute("disabled")).toBeNull());
  await user.click(button);
  expect(turnIsolationOff).not.toHaveBeenCalled();

  await user.click(screen.getByRole("button", { name: "Stop it now" }));

  expect(turnIsolationOff).toHaveBeenCalledExactlyOnceWith("p1", true);
});
