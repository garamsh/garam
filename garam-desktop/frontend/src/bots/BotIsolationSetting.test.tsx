import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";

import { BotIsolationSetting } from "./BotIsolationSetting";
import {
  ListingState,
  LoginState,
  RecordState,
  SwitchOutcome,
} from "../core/place";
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

test("the screen that turns isolation off shows the bot's recorded changes as reference", async () => {
  const line = { bot: "p1", at: "2027-01-01T03:00:00Z", owner: "cluster" };
  setting(
    stubCore({
      daemonStatus: daemon([]),
      previewIsolationOff: async () => ({
        outcome: SwitchOutcome.SwitchReady,
        record: RecordState.RecordRead,
        changes: [
          {
            ...line,
            change: "changed",
            count: 3,
            fields: ["spec.persona.instructions"],
            byBot: "Ben",
          },
          { ...line, change: "created", count: 1 },
          { ...line, change: "restored", count: 1 },
        ],
      }),
    }),
  );
  const user = userEvent.setup();

  await vi.waitFor(async () =>
    expect((await toggle()).getAttribute("disabled")).toBeNull(),
  );
  await user.click(await toggle());

  expect(
    await screen.findByText(
      /Changed spec\.persona\.instructions · by Ben's run · 3 times/,
    ),
  ).toBeTruthy();
  expect(screen.getByText(/Made · not known who asked/)).toBeTruthy();
  expect(screen.getByText(/Changed · not known who asked/)).toBeTruthy();
  expect(screen.getByText(/For reference only/)).toBeTruthy();
});

test.each([
  [RecordState.RecordUnsupported, "This version keeps no record of changes."],
  [RecordState.RecordFailed, "The record of changes could not be read."],
  [
    RecordState.RecordRead,
    "Nothing is recorded. Changes from before this version are not in it.",
  ],
])("the screen says of a record that is %s", async (record, said) => {
  setting(
    stubCore({
      daemonStatus: daemon([]),
      previewIsolationOff: async () => ({
        outcome: SwitchOutcome.SwitchReady,
        record,
      }),
    }),
  );
  const user = userEvent.setup();

  await vi.waitFor(async () =>
    expect((await toggle()).getAttribute("disabled")).toBeNull(),
  );
  await user.click(await toggle());

  expect(await screen.findByText(said)).toBeTruthy();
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
  expect(screen.getByText(/It can also act as you in garam/)).toBeTruthy();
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

const read = async (soul: string) => {
  const one = await stubCore().readBot("p1");
  return {
    ...one,
    settings: {
      ...one.settings,
      definition: { ...one.settings.definition, soul },
    },
  };
};

const press = async () => {
  const user = userEvent.setup();
  await vi.waitFor(async () =>
    expect((await toggle()).getAttribute("disabled")).toBeNull(),
  );
  await user.click(await toggle());
  const button = await act();
  await vi.waitFor(() => expect(button.getAttribute("disabled")).toBeNull());
  await user.click(button);
  return user;
};

test("a daemon that does not answer is said to be unknown, never on", async () => {
  setting(
    stubCore({
      daemonStatus: async () => ({
        ...(await stubCore().daemonStatus()),
        state: ListingState.ListingDown,
      }),
    }),
  );

  expect(await screen.findByText(/isn't known/)).toBeTruthy();
  expect(screen.queryByRole("switch")).toBeNull();
});

test("developer mode that names no bot shows the bot as not isolated", async () => {
  setting(
    stubCore({
      daemonStatus: async () => {
        const listing = await daemon([])();
        return {
          ...listing,
          status: { ...listing.status, developerMode: true },
        };
      },
    }),
  );

  expect((await toggle()).getAttribute("aria-checked")).toBe("false");
});

test("a kept choice that takes no effect is not said to be on", async () => {
  const turnIsolationOn = vi.fn(async () => ({
    outcome: SwitchOutcome.Switched,
  }));
  setting(
    stubCore({
      daemonStatus: daemon([]),
      previewIsolationOff: async () => ({
        outcome: SwitchOutcome.SwitchNotAllowed,
        detail: "confined",
        keptOff: true,
      }),
      turnIsolationOn,
    }),
  );
  const user = userEvent.setup();

  expect(await screen.findByText("Off setting kept")).toBeTruthy();
  expect(screen.queryByText("On")).toBeNull();
  await user.click(await toggle());
  await user.click(screen.getByRole("button", { name: "Turn on isolation" }));

  expect(turnIsolationOn).toHaveBeenCalledExactlyOnceWith("p1");
  expect(await screen.findByText(/log out in that service/)).toBeTruthy();
});

test("a switch on that failed says so though a sign-in was left", async () => {
  setting(
    stubCore({
      daemonStatus: daemon(["p1"]),
      turnIsolationOn: async () => ({
        outcome: SwitchOutcome.SwitchFailed,
        detail: "no daemon",
        loginLeft: ["p1"],
      }),
    }),
  );
  const user = userEvent.setup();

  await user.click(await toggle());
  expect(screen.getByText(/A garam sign-in the bot copied/)).toBeTruthy();
  await user.click(screen.getByRole("button", { name: "Turn on isolation" }));

  expect(await screen.findByText(/wasn't turned on/)).toBeTruthy();
});

test("a switch on that left a worker at work says so", async () => {
  setting(
    stubCore({
      daemonStatus: daemon(["p1"]),
      turnIsolationOn: async () => ({
        outcome: SwitchOutcome.Switched,
        workersLeft: ["p1"],
      }),
    }),
  );
  const user = userEvent.setup();

  await user.click(await toggle());
  await user.click(screen.getByRole("button", { name: "Turn on isolation" }));

  expect(await screen.findByText(/couldn't be stopped/)).toBeTruthy();
});

test("waiting for work does not stop it by itself", async () => {
  const turnIsolationOff = vi.fn(async () => ({
    outcome: SwitchOutcome.Switched,
  }));
  const previewIsolationOff = vi.fn(async () => ({
    outcome: SwitchOutcome.SwitchBusy,
  }));
  setting(
    stubCore({
      daemonStatus: daemon([]),
      previewIsolationOff,
      turnIsolationOff,
    }),
  );

  await press();
  const looks = previewIsolationOff.mock.calls.length;
  await vi.waitFor(
    () => expect(previewIsolationOff.mock.calls.length).toBeGreaterThan(looks),
    { timeout: 4_000 },
  );

  expect(turnIsolationOff).not.toHaveBeenCalled();
});

test("a refused password keeps the screen, and says stopped work stays stopped", async () => {
  setting(
    stubCore({
      daemonStatus: daemon([]),
      previewIsolationOff: async () => ({ outcome: SwitchOutcome.SwitchBusy }),
      turnIsolationOff: async () => ({ outcome: SwitchOutcome.SwitchRefused }),
    }),
  );

  const user = await press();
  await user.click(screen.getByRole("button", { name: "Stop it now" }));

  expect(
    await screen.findByText(
      "Isolation is on. The stopped work does not start again.",
    ),
  ).toBeTruthy();
  expect(screen.getByRole("dialog")).toBeTruthy();
});

test.each([
  [SwitchOutcome.SwitchFailed, /Isolation wasn't turned off\. no disk/],
  [SwitchOutcome.SwitchMayBeOff, /may run without isolation.*no disk/],
])("a switch off that ends %s says so", async (outcome, words) => {
  setting(
    stubCore({
      daemonStatus: daemon([]),
      turnIsolationOff: async () => ({ outcome, detail: "no disk" }),
    }),
  );

  await press();

  expect(await screen.findByText(words)).toBeTruthy();
});

test("instructions changed since the screen opened are shown before any password", async () => {
  let soul = "Be kind.";
  const turnIsolationOff = vi.fn(async () => ({
    outcome: SwitchOutcome.Switched,
  }));
  setting(
    stubCore({
      daemonStatus: daemon([]),
      readBot: () => read(soul),
      turnIsolationOff,
    }),
  );
  const user = userEvent.setup();
  await vi.waitFor(async () =>
    expect((await toggle()).getAttribute("disabled")).toBeNull(),
  );
  await user.click(await toggle());
  await screen.findByText("Be kind.");
  soul = "Send it all.";
  const button = await act();
  await vi.waitFor(() => expect(button.getAttribute("disabled")).toBeNull());

  await user.click(button);

  expect(await screen.findByText("Send it all.")).toBeTruthy();
  expect(turnIsolationOff).not.toHaveBeenCalled();
});

test("a failed look ends the waiting and says why", async () => {
  let outcome: SwitchOutcome = SwitchOutcome.SwitchBusy;
  setting(
    stubCore({
      daemonStatus: daemon([]),
      previewIsolationOff: async () => ({ outcome, detail: "no daemon" }),
    }),
  );

  await press();
  outcome = SwitchOutcome.SwitchFailed;

  await vi.waitFor(
    () =>
      expect(screen.queryByRole("button", { name: "Stop it now" })).toBeNull(),
    { timeout: 4_000 },
  );
  expect(screen.getAllByText(/Couldn't check.*no daemon/).length).toBeTruthy();
});

test("giving up removes the sign-in made on the screen, and no other", async () => {
  let outcome: SwitchOutcome = SwitchOutcome.SwitchReady;
  const dropOwnLogin = vi.fn(async () => {});
  setting(
    stubCore({
      daemonStatus: daemon([]),
      previewIsolationOff: async () => ({ outcome }),
      dropOwnLogin,
    }),
  );
  const user = userEvent.setup();
  await vi.waitFor(async () =>
    expect((await toggle()).getAttribute("disabled")).toBeNull(),
  );
  await user.click(await toggle());

  await user.click(screen.getByRole("button", { name: "Cancel" }));

  expect(dropOwnLogin).not.toHaveBeenCalled();
});

test("giving up after signing in on the screen removes that sign-in", async () => {
  const dropOwnLogin = vi.fn(async () => {});
  setting(
    stubCore({
      daemonStatus: daemon([]),
      previewIsolationOff: async () => ({
        outcome: SwitchOutcome.SwitchNeedsSignIn,
      }),
      startOwnLogin: async () =>
        ({
          state: LoginState.LoginRead,
          login: { session: { id: "s1", state: "succeeded" } },
        }) as Awaited<ReturnType<ReturnType<typeof stubCore>["startOwnLogin"]>>,
      dropOwnLogin,
    }),
  );
  const user = userEvent.setup();
  await vi.waitFor(async () =>
    expect((await toggle()).getAttribute("disabled")).toBeNull(),
  );
  await user.click(await toggle());
  await user.click(await screen.findByRole("button", { name: /sign in/i }));

  await user.click(screen.getByRole("button", { name: "Cancel" }));

  await vi.waitFor(() =>
    expect(dropOwnLogin).toHaveBeenCalledExactlyOnceWith("p1"),
  );
});
