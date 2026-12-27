import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import type { Notifications as Kinds } from "../core/account";
import { Look } from "../settings/Look";
import { Notifications } from "../settings/Notifications";
import { Profile } from "../auth/Profile";
import { chooseTheme, followSystemTheme, storedTheme } from "../settings/theme";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const sam = {
  id: "grn:user:sam",
  name: "Sam",
  orgs: [{ id: "o1", name: "Acme" }],
};

test("the profile shows the name and organizations and signs out", () => {
  const signOut = vi.fn();
  render(<Profile signedIn person={sam} signIn={() => {}} signOut={signOut} />);

  expect(
    screen.getByRole("heading", { level: 1, name: "Profile" }),
  ).toBeDefined();
  expect(screen.getByText("Sam")).toBeDefined();
  expect(
    screen.getByRole("region", { name: "Organizations" }).textContent,
  ).toContain("Acme");
  fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
  expect(signOut).toHaveBeenCalled();
});

test("the profile disconnects this device", () => {
  const disconnect = vi.fn();
  render(
    <Profile
      signedIn
      person={sam}
      signIn={() => {}}
      signOut={() => {}}
      disconnect={disconnect}
    />,
  );

  fireEvent.click(
    screen.getByRole("button", { name: "Disconnect this device" }),
  );
  expect(disconnect, "one click only asks").not.toHaveBeenCalled();
  screen.getByText("Deletes the session and the device key from the keychain.");
  fireEvent.click(
    screen.getByRole("button", { name: "Disconnect this device" }),
  );
  expect(disconnect).toHaveBeenCalledOnce();
});

test("the profile leaves the device connected when the person cancels", () => {
  const disconnect = vi.fn();
  render(
    <Profile
      signedIn
      person={sam}
      signIn={() => {}}
      signOut={() => {}}
      disconnect={disconnect}
    />,
  );

  fireEvent.click(
    screen.getByRole("button", { name: "Disconnect this device" }),
  );
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

  expect(disconnect).not.toHaveBeenCalled();
  expect(
    screen.queryByText(
      "Deletes the session and the device key from the keychain.",
    ),
  ).toBeNull();
});

test("the profile of a disconnected device says to sign in again, and says where garam was not reached", () => {
  const { rerender } = render(
    <Profile
      signedIn={false}
      signIn={() => {}}
      signOut={() => {}}
      disconnected="revoked"
    />,
  );
  expect(screen.getByRole("status").textContent).toBe(
    "This device is disconnected. Sign in to use it again.",
  );
  expect(screen.getByRole("button", { name: "Sign in" })).toBeDefined();

  rerender(
    <Profile
      signedIn={false}
      signIn={() => {}}
      signOut={() => {}}
      disconnected="unreached"
    />,
  );
  expect(screen.getByRole("status").textContent).toContain("wasn’t reached");
});

test("the profile of a PC with no account offers signing in", () => {
  const signIn = vi.fn();
  render(<Profile signedIn={false} signIn={signIn} signOut={() => {}} />);

  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  expect(signIn).toHaveBeenCalled();
  expect(screen.queryByRole("button", { name: "Sign out" })).toBeNull();
  expect(screen.queryByText("Not signed in.")).toBeNull();
});

test("the profile holds its place before the core says whether it is signed in", () => {
  render(<Profile signIn={() => {}} signOut={() => {}} />);
  expect(
    screen.getByRole("heading", { level: 1, name: "Profile" }),
  ).toBeDefined();
  expect(screen.getByRole("status").getAttribute("aria-busy")).toBe("true");
  expect(screen.queryByRole("button")).toBeNull();
});

test("the profile of a person in no organization leaves the line out", () => {
  render(
    <Profile
      signedIn
      person={{ id: "grn:user:sam", name: "Sam", orgs: [] }}
      signIn={() => {}}
      signOut={() => {}}
    />,
  );
  expect(screen.queryByText("Organizations")).toBeNull();
  expect(screen.queryByText("None")).toBeNull();
});

test("the profile says so when the person could not be read", () => {
  render(<Profile signedIn signIn={() => {}} signOut={() => {}} />);
  expect(screen.getByText("Couldn’t read the name.")).toBeDefined();
});

function store() {
  const kept = new Map<string, string>();
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => kept.get(key) ?? null,
    setItem: (key: string, value: string) => void kept.set(key, value),
  });
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener: () => {},
  }));
  return kept;
}

// What the select's list asks of jsdom, which it does not have.
Element.prototype.hasPointerCapture = () => false;
Element.prototype.scrollIntoView = () => {};

// Opens a setting's select and picks one of its choices.
async function choose(select: string | RegExp, choice: string) {
  fireEvent.keyDown(await screen.findByRole("combobox", { name: select }), {
    key: "ArrowDown",
  });
  fireEvent.click(await screen.findByRole("option", { name: choice }));
}

beforeEach(() => document.documentElement.classList.remove("dark"));

test("look keeps the chosen theme and applies it at once", async () => {
  const kept = store();
  render(<Look />);
  expect(screen.getByRole("combobox", { name: "Theme" }).textContent).toBe(
    "System",
  );

  await choose("Theme", "Dark");

  expect(kept.get("garam-theme")).toBe("dark");
  expect(document.documentElement.classList.contains("dark")).toBe(true);
  await choose("Theme", "Light");
  expect(document.documentElement.classList.contains("dark")).toBe(false);
});

test("the app starts in the theme that was kept", () => {
  store();
  chooseTheme("dark");
  document.documentElement.classList.remove("dark");

  followSystemTheme();

  expect(storedTheme()).toBe("dark");
  expect(document.documentElement.classList.contains("dark")).toBe(true);
});

test("the name is changed from the profile and the new one is asked for", async () => {
  const rename = vi.fn(async () => {});
  render(
    <Profile
      signedIn
      person={sam}
      signIn={() => {}}
      signOut={() => {}}
      rename={rename}
    />,
  );

  fireEvent.click(screen.getByRole("button", { name: "Change name" }));
  fireEvent.change(screen.getByLabelText("Name"), {
    target: { value: "Sam L." },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  expect(rename).toHaveBeenCalledWith("Sam L.");
  expect(
    await screen.findByRole("button", { name: "Change name" }),
  ).toBeDefined();
});

test("a name the platform refuses is said and stays in the box", async () => {
  const rename = vi.fn(async () => {
    throw new Error("a nickname is at most 100 characters");
  });
  render(
    <Profile
      signedIn
      person={sam}
      signIn={() => {}}
      signOut={() => {}}
      rename={rename}
    />,
  );

  fireEvent.click(screen.getByRole("button", { name: "Change name" }));
  fireEvent.change(screen.getByLabelText("Name"), {
    target: { value: "x" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t change the name: a nickname is at most 100 characters",
  );
  expect((screen.getByLabelText("Name") as HTMLInputElement).value).toBe("x");
});

test("an empty name cannot be saved", () => {
  render(
    <Profile
      signedIn
      person={sam}
      signIn={() => {}}
      signOut={() => {}}
      rename={async () => {}}
    />,
  );

  fireEvent.click(screen.getByRole("button", { name: "Change name" }));
  fireEvent.change(screen.getByLabelText("Name"), { target: { value: "  " } });

  expect(
    (screen.getByRole("button", { name: "Save" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
});

test("the notifications show what the account keeps and keep each change", async () => {
  const setNotification = vi.fn(async (kind: keyof Kinds, on: boolean) => ({
    chats: true,
    faults: false,
    [kind]: on,
  }));
  render(
    <Notifications
      core={{
        notifications: async () => ({
          chats: true,
          faults: false,
        }),
        setNotification,
      }}
    />,
  );

  const faults = await screen.findByRole("switch", {
    name: /Bot problems/,
  });
  await waitFor(() => expect(faults.matches(":disabled")).toBe(false));
  expect(faults.getAttribute("aria-checked")).toBe("false");
  expect(
    screen.getByRole("switch", { name: /Chats/ }).getAttribute("aria-checked"),
  ).toBe("true");

  fireEvent.click(faults);

  await waitFor(() => expect(faults.getAttribute("aria-checked")).toBe("true"));
  expect(setNotification).toHaveBeenCalledWith("faults", true);
  expect(setNotification).toHaveBeenCalledTimes(1);
});

test("the notifications take no second change while one is on its way", async () => {
  let answer: (kinds: Kinds) => void = () => {};
  const setNotification = vi.fn(
    () => new Promise<Kinds>((resolve) => (answer = resolve)),
  );
  render(
    <Notifications
      core={{
        notifications: async () => ({
          chats: true,
          faults: true,
        }),
        setNotification,
      }}
    />,
  );
  const chats = await screen.findByRole("switch", { name: /Chats/ });
  await waitFor(() => expect(chats.matches(":disabled")).toBe(false));

  fireEvent.click(chats);
  fireEvent.click(screen.getByRole("switch", { name: /Bot problems/ }));

  expect(setNotification).toHaveBeenCalledTimes(1);
  answer({ chats: false, faults: true });
  await waitFor(() => expect(chats.matches(":disabled")).toBe(false));
});

test("the notifications say so, and stay as they were, when the change is refused", async () => {
  render(
    <Notifications
      core={{
        notifications: async () => ({
          chats: true,
          faults: true,
        }),
        setNotification: async () => {
          throw new Error("offline");
        },
      }}
    />,
  );
  const chats = await screen.findByRole("switch", {
    name: /Chats/,
  });
  await waitFor(() => expect(chats.matches(":disabled")).toBe(false));

  fireEvent.click(chats);

  expect((await screen.findByRole("alert")).textContent).toContain("offline");
  expect(chats.getAttribute("aria-checked")).toBe("true");
});

test("the notifications say so when the account cannot be read", async () => {
  render(
    <Notifications
      core={{
        notifications: async () => {
          throw new Error("not signed in");
        },
        setNotification: async (kind, on) => ({
          chats: true,
          faults: true,
          [kind]: on,
        }),
      }}
    />,
  );

  expect((await screen.findByRole("alert")).textContent).toContain(
    "not signed in",
  );
  expect(
    screen.getByRole("switch", { name: /Chats/ }).matches(":disabled"),
  ).toBe(true);
});

// Notifications are kept with the account, so a signed-out person is
// offered the sign-in rather than choices that fail.
test("notifications offer the sign-in where no account is signed in", async () => {
  const notifications = vi.fn(async () => ({ chats: true, faults: true }));
  const signIn = vi.fn();
  render(
    <Notifications
      core={{ notifications, setNotification: vi.fn() }}
      signedIn={false}
      signIn={signIn}
    />,
  );

  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  expect(signIn).toHaveBeenCalledOnce();
  expect(screen.queryByRole("switch")).toBeNull();
  expect(notifications).not.toHaveBeenCalled();
});

test("the profile opens where the account is deleted, and says why it could not", async () => {
  const deleteAccount = vi.fn(async () => {});
  render(
    <Profile
      signedIn
      person={sam}
      signIn={() => {}}
      signOut={() => {}}
      deleteAccount={deleteAccount}
    />,
  );
  const button = screen.getByRole("button", { name: "Delete account" });

  fireEvent.click(button);
  expect(deleteAccount).toHaveBeenCalledOnce();
  expect(screen.queryByRole("alert")).toBeNull();

  deleteAccount.mockRejectedValueOnce(new Error("no browser"));
  fireEvent.click(button);
  expect((await screen.findByRole("alert")).textContent).toBe("no browser");
});
