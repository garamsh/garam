import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { forgetHeld, HeldFor } from "@garam/design/hooks/use-held";
import { afterEach, expect, test, vi } from "vitest";

import type { Session, SignInWays } from "../core/account";
import type { Core } from "../core/place";
import { stubAccount } from "../testing/stubAccount";
import { Profile } from "./Profile";

afterEach(cleanup);

const sam = { id: "grn:user:sam", name: "Sam", orgs: [] };

const added = "2026-12-03T04:00:00Z";

const session = (id: string, over: Partial<Session> = {}): Session => ({
  id,
  browser: false,
  name: id,
  createdAt: added,
  current: false,
  ...over,
});

function show(
  core: Partial<Core>,
  over: Partial<Parameters<typeof Profile>[0]> = {},
) {
  const signOut = vi.fn();
  const openAccount = vi.fn(async () => {});
  render(
    <Profile
      core={{ ...stubAccount, ...core } as Core}
      signedIn
      person={sam}
      signIn={() => {}}
      signOut={signOut}
      openAccount={openAccount}
      {...over}
    />,
  );
  return { signOut, openAccount };
}

const ways = (over: Partial<SignInWays>) => async (): Promise<SignInWays> => ({
  ways: [],
  password: false,
  providers: [],
  ...over,
});

const block = async (name: string) =>
  within(await screen.findByRole("region", { name }));

const labels = (of: ReturnType<typeof within>) =>
  of
    .queryAllByRole("button")
    .map((b: HTMLElement) => b.getAttribute("aria-label"));

test("each way to sign in opens the person's page, and only what this garam can add is offered", async () => {
  const { openAccount } = show({
    signInWays: ways({
      ways: [
        { kind: "google", addedAt: added },
        { kind: "email", addedAt: added },
      ],
      password: true,
      providers: ["google", "email"],
    }),
  });

  const methods = await block("Sign-in methods");

  expect(labels(methods)).toEqual([
    "Disconnect: Google, opens in the browser",
    "Change password: Email and password, opens in the browser",
    "Disconnect: Email and password, opens in the browser",
  ]);
  expect(methods.queryByText("Apple")).toBeNull();
  for (const button of methods.getAllByRole("button")) fireEvent.click(button);
  expect(openAccount).toHaveBeenCalledTimes(3);
});

test("the only way to sign in cannot be disconnected, and one the server offers can be connected", async () => {
  show({
    signInWays: ways({
      ways: [{ kind: "google", addedAt: added }],
      providers: ["google", "apple"],
    }),
  });

  const methods = await block("Sign-in methods");

  expect(labels(methods)).toEqual(["Connect: Apple, opens in the browser"]);
});

test("a kind of way the app does not know has a general name", async () => {
  show({
    signInWays: ways({ ways: [{ kind: "passkey", addedAt: added }] }),
  });

  expect(
    (await block("Sign-in methods")).getByText("Another way"),
  ).toBeDefined();
});

test("the ways are read again on coming back to the app", async () => {
  const signInWays = vi.fn(ways({ providers: ["apple"] }));
  show({ signInWays });
  await block("Sign-in methods");
  signInWays.mockImplementation(
    ways({ ways: [{ kind: "apple", addedAt: added }] }),
  );

  fireEvent.focus(window);

  expect(await screen.findByText(/^Connected/)).toBeDefined();
});

test("another device is signed out once the person says yes, and the list is read again", async () => {
  let kept = [session("here", { current: true }), session("laptop")];
  const revokeSession = vi.fn(async (id: string) => {
    kept = kept.filter((one) => one.id !== id);
  });
  const { signOut } = show({ sessions: async () => kept, revokeSession });

  fireEvent.click(
    await screen.findByRole("button", { name: "Sign out: laptop" }),
  );
  expect(revokeSession).not.toHaveBeenCalled();
  fireEvent.click(
    within(screen.getByRole("alertdialog")).getByRole("button", {
      name: "Sign out",
    }),
  );

  await waitFor(() => expect(screen.queryByText("laptop")).toBeNull());
  expect(revokeSession).toHaveBeenCalledWith("laptop");
  expect(signOut).not.toHaveBeenCalled();
});

test("this device is signed out as the app signs out, not by revoking", async () => {
  const revokeSession = vi.fn(async () => {});
  const { signOut } = show({
    sessions: async () => [session("here", { current: true })],
    revokeSession,
  });

  fireEvent.click(
    await screen.findByRole("button", { name: "Sign out: here" }),
  );
  fireEvent.click(
    within(screen.getByRole("alertdialog")).getByRole("button", {
      name: "Sign out",
    }),
  );

  await waitFor(() => expect(signOut).toHaveBeenCalledOnce());
  expect(revokeSession).not.toHaveBeenCalled();
});

test("signing the other devices out leaves this one", async () => {
  const revokeSession = vi.fn(async () => {});
  show({
    sessions: async () => [
      session("here", { current: true }),
      session("laptop"),
      session("web", { browser: true, name: "" }),
    ],
    revokeSession,
  });

  fireEvent.click(
    await screen.findByRole("button", {
      name: "Sign out all other devices",
    }),
  );
  fireEvent.click(
    within(screen.getByRole("alertdialog")).getByRole("button", {
      name: "Sign out",
    }),
  );

  await waitFor(() => expect(revokeSession).toHaveBeenCalledTimes(2));
  expect(revokeSession.mock.calls).toEqual([["laptop"], ["web"]]);
});

test("where the lists cannot be read, it says so and still signs out", async () => {
  const refused = async () => {
    throw new Error("the server does not have this yet");
  };
  const { signOut } = show({ signInWays: refused, sessions: refused });

  expect(
    await screen.findByText(/^Couldn’t read how you sign in/),
  ).toBeDefined();
  expect(await screen.findByText(/^Couldn’t read your devices/)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
  expect(signOut).toHaveBeenCalledOnce();
});

test("a PC with no account reads neither list", () => {
  const signInWays = vi.fn(ways({}));
  const sessions = vi.fn(async () => []);
  show({ signInWays, sessions }, { signedIn: false, person: undefined });

  expect(signInWays).not.toHaveBeenCalled();
  expect(sessions).not.toHaveBeenCalled();
});

test("a list that does not hold this app leaves the screen's sign-out", async () => {
  const sessions = vi.fn(async () => [session("laptop")]);
  const { signOut } = show({ sessions });
  await waitFor(() => expect(sessions).toHaveBeenCalled());
  await act(async () => {});

  fireEvent.click(screen.getByRole("button", { name: "Sign out" }));

  expect(signOut).toHaveBeenCalledOnce();
});

test("a failure to sign one device out does not leave the others signed in, and says how many stayed", async () => {
  const revokeSession = vi.fn(async (id: string) => {
    if (id === "laptop") throw new Error("garam refused");
  });
  show({
    sessions: async () => [
      session("here", { current: true }),
      session("laptop"),
      session("web", { browser: true, name: "" }),
    ],
    revokeSession,
  });

  fireEvent.click(
    await screen.findByRole("button", { name: "Sign out all other devices" }),
  );
  fireEvent.click(
    within(screen.getByRole("alertdialog")).getByRole("button", {
      name: "Sign out",
    }),
  );

  expect(await screen.findByText(/^Devices not signed out: 1\./)).toBeDefined();
  expect(revokeSession.mock.calls).toEqual([["laptop"], ["web"]]);
});

test("an account remote use is offered to is told, before signing out here that the phone is to be connected again", async () => {
  for (const offered of [true, false]) {
    show({
      sessions: async () => [session("here", { current: true })],
      remote: { offered: async () => offered } as unknown as Core["remote"],
    });
    await act(async () => {});

    fireEvent.click(
      await screen.findByRole("button", { name: "Sign out: here" }),
    );

    expect(
      within(screen.getByRole("alertdialog")).queryByText(/your phone/) !==
        null,
    ).toBe(offered);
    cleanup();
  }
});

test("draws the ways and sessions read before while it reads them again", async () => {
  let read = {
    signInWays: ways({ password: true }),
    sessions: async () => [session("here", { current: true })],
  };
  const core = {
    ...stubAccount,
    signInWays: () => read.signInWays(),
    sessions: () => read.sessions(),
  } as Core;
  const screenOf = (
    <HeldFor account="sam">
      <Profile
        core={core}
        signedIn
        person={sam}
        signIn={() => {}}
        signOut={() => {}}
        openAccount={async () => {}}
      />
    </HeldFor>
  );
  const first = render(screenOf);
  await waitFor(() => expect(screen.getAllByRole("region")).toHaveLength(3));
  first.unmount();
  read = {
    signInWays: () => new Promise(() => {}),
    sessions: () => new Promise(() => {}),
  };

  render(screenOf);
  expect(screen.getAllByRole("region")).toHaveLength(3);
  forgetHeld();
});

test.each(["signInWays", "sessions"] as const)(
  "a sign-in that is gone is said as signed out, with the way in, where %s finds it",
  async (read) => {
    const signIn = vi.fn();
    show(
      {
        signInWays: ways({ ways: [{ kind: "google", addedAt: added }] }),
        sessions: async () => [session("here", { current: true })],
        [read]: async () => {
          throw new Error("signed out", {
            cause: { code: "account.signed_out" },
          });
        },
      },
      { signIn },
    );

    expect(
      await screen.findByText("Your sign-in ended. Sign in again."),
    ).toBeDefined();
    expect(
      screen.queryByRole("region", { name: "Sign-in methods" }),
    ).toBeNull();
    expect(screen.queryByText(/could not|couldn't/i)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /sign in/i }));
    expect(signIn).toHaveBeenCalled();
  },
);

test("a read that fails for another reason keeps the account shown", async () => {
  show({
    signInWays: async () => {
      throw new Error("garam did not answer");
    },
  });

  expect(await screen.findByText(/garam did not answer/)).toBeDefined();
  expect(screen.queryByText("Your sign-in ended. Sign in again.")).toBeNull();
});
