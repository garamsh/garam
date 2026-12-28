import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";

import { type Device, ProfileDevices } from "../devices";
import { SettingsProvider } from "../env";
import { ProfileSettings } from "../profile";

const t = (word: string, values?: Record<string, string>) =>
  [word, ...Object.values(values ?? {})].join(" ");

function show(node: ReactNode) {
  return render(<SettingsProvider env={{ t }}>{node}</SettingsProvider>);
}

function device(id: string, extra: Partial<Device> = {}): Device {
  return {
    id,
    kind: "browser",
    name: `device ${id}`,
    askTitle: `ask ${id}`,
    ask: "why",
    signOut: vi.fn(async () => {}),
    ...extra,
  };
}

const lines = () =>
  within(screen.getByRole("region", { name: "prefs.devices" }))
    .getAllByRole("listitem")
    .map((one) => one.textContent);

describe("the devices", () => {
  it("puts this one first and holds the rest back until asked", async () => {
    show(
      <ProfileDevices
        devices={[
          ...["1", "2", "3", "4", "5", "6"].map((id) => device(id)),
          device("7", { current: true }),
        ]}
      />,
    );
    expect(lines()[0]).toContain("prefs.device");
    expect(screen.queryByText("device 6")).toBeNull();
    await userEvent.click(
      screen.getByRole("button", { name: "prefs.moreDevices 2" }),
    );
    expect(screen.getByText("device 6")).toBeDefined();
  });

  it("signs one out only after the person says so, and says a refusal", async () => {
    const signOut = vi.fn(async () => {
      throw new Error("refused");
    });
    show(<ProfileDevices devices={[device("1", { signOut })]} />);
    await userEvent.click(
      screen.getByRole("button", { name: "prefs.signOut: device 1" }),
    );
    expect(signOut).not.toHaveBeenCalled();
    await userEvent.click(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: "prefs.signOut",
      }),
    );
    expect(signOut).toHaveBeenCalled();
    expect((await screen.findByRole("alert")).textContent).toBe("refused");
  });

  it("offers every other one only where there is another", async () => {
    const signOutOthers = vi.fn(async () => {});
    const { rerender } = show(
      <ProfileDevices
        devices={[device("1", { current: true })]}
        signOutOthers={signOutOthers}
      />,
    );
    expect(screen.queryByText("prefs.signOutOthers")).toBeNull();
    rerender(
      <SettingsProvider env={{ t }}>
        <ProfileDevices
          devices={[device("1", { current: true }), device("2")]}
          signOutOthers={signOutOthers}
        />
      </SettingsProvider>,
    );
    await userEvent.click(screen.getByText("prefs.signOutOthers"));
    await userEvent.click(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: "prefs.signOut",
      }),
    );
    expect(signOutOthers).toHaveBeenCalled();
  });
});

describe("the profile", () => {
  const account = {
    signedIn: true as const,
    name: "Sam",
    organizations: [{ id: "a", name: "Acme" }],
    signOut: () => {},
  };

  it("offers to sign this device out only where no devices are listed", () => {
    const { rerender } = show(<ProfileSettings account={account} />);
    expect(screen.getByRole("button", { name: "prefs.signOut" })).toBeDefined();
    rerender(
      <SettingsProvider env={{ t }}>
        <ProfileSettings account={account} devices={<p>listed</p>} />
      </SettingsProvider>,
    );
    expect(screen.queryByRole("button", { name: "prefs.signOut" })).toBeNull();
  });

  it("says why the place to delete the account did not open", async () => {
    show(
      <ProfileSettings
        account={{
          ...account,
          deleteAccount: async () => {
            throw new Error("no browser");
          },
        }}
      />,
    );
    await userEvent.click(
      screen.getByRole("button", { name: "prefs.deleteAccount" }),
    );
    expect((await screen.findByRole("alert")).textContent).toBe("no browser");
  });
});

describe("the organizations", () => {
  const mount = (leave?: () => Promise<void>) =>
    show(
      <ProfileSettings
        account={{
          signedIn: true,
          name: "Sam",
          signOut: () => {},
          organizations: [{ id: "a", name: "Acme", role: "owner", leave }],
        }}
      />,
    );
  const line = () =>
    within(screen.getByRole("region", { name: "prefs.organizations" }));

  it("says the person's role and offers no way out unless they may leave", () => {
    mount();
    expect(line().getByText("owner")).toBeDefined();
    expect(line().queryByRole("button")).toBeNull();
  });

  it("leaves only after the person says so, and says a refusal", async () => {
    const leave = vi.fn(async () => {
      throw new Error("refused");
    });
    mount(leave);
    const out = { name: "prefs.leaveNamed Acme" };
    await userEvent.click(line().getByRole("button", out));
    expect(leave).not.toHaveBeenCalled();
    await userEvent.click(line().getByRole("button", out));
    expect(leave).toHaveBeenCalledOnce();
    expect(await line().findByText("refused")).toBeDefined();
  });

  it("is not left by pressing twice where the button was", async () => {
    const leave = vi.fn(async () => {});
    mount(leave);
    const atTheEnd = () => line().getAllByRole("button").at(-1)!;
    await userEvent.click(atTheEnd());
    await userEvent.click(atTheEnd());
    expect(leave).not.toHaveBeenCalled();
  });
});

// jsdom lays nothing out, so what is held is which width each split
// asks: the menu column takes part of the window.
describe("the profile's columns", () => {
  it("split by their own width, not the window's", () => {
    show(<ProfileDevices devices={[device("1")]} />);
    const block = screen.getByRole("region", { name: "prefs.devices" });
    const marked = [block, ...block.querySelectorAll("*")].flatMap((one) =>
      (one.getAttribute("class") ?? "").split(" "),
    );
    expect(marked.filter((one) => /^(max-)?md:(grid|pl-)/.test(one))).toEqual(
      [],
    );
    expect(marked).toContain("@container");
  });
});

describe("this device", () => {
  it("is not disconnected by pressing twice where the button was", async () => {
    const disconnect = vi.fn();
    show(
      <ProfileSettings
        account={{ signedIn: true, signOut: () => {}, disconnect }}
      />,
    );
    const atTheEnd = () =>
      within(screen.getByRole("region", { name: "prefs.devices" }))
        .getAllByRole("button")
        .at(-1)!;
    await userEvent.click(atTheEnd());
    await userEvent.click(atTheEnd());
    expect(disconnect).not.toHaveBeenCalled();
  });
});
