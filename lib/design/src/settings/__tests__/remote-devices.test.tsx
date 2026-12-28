import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { RemoteDevices } from "../remote-devices";
import type { RemoteApproval, RemotePort, RemoteStatus } from "../remote-port";

const t = (word: string, values?: Record<string, string>) =>
  [word, ...Object.values(values ?? {})].join(" ");

const listed: RemoteStatus = {
  on: true,
  stopped: "",
  listed: true,
  web: false,
  name: "desk",
  devices: [
    {
      id: "aa",
      name: "desk",
      kind: "pc",
      self: true,
      added: 1,
      by: "",
      fresh: false,
      left: false,
      released: false,
    },
    {
      id: "bb",
      name: "pocket",
      kind: "phone",
      self: false,
      added: 1,
      by: "desk",
      fresh: false,
      left: false,
      released: false,
    },
  ],
  problem: "",
  clockWrong: false,
};

const fresh: RemoteStatus = {
  ...listed,
  on: false,
  listed: false,
  devices: [],
};

const approval = (next: Partial<RemoteApproval>): RemoteApproval => ({
  id: "01",
  side: "listed",
  way: "numbers",
  step: "other",
  qr: [],
  number: "",
  reason: "",
  ends: Date.now() + 120_000,
  ...next,
});

// A port whose approval is what the test last put there.
function fake(status: RemoteStatus, more: Partial<RemotePort> = {}) {
  let at: RemoteApproval | undefined;
  const set = (next: Partial<RemoteApproval>) => (at = approval(next));
  const port: RemotePort = {
    status: async () => status,
    elsewhere: async () => false,
    approvable: async () => false,
    turnOn: vi.fn(async () => {}),
    startAnew: vi.fn(async () => {}),
    turnOff: vi.fn(async () => {}),
    serveWeb: vi.fn(async () => {}),
    goOn: vi.fn(async () => {}),
    add: vi.fn(async () => set({})),
    join: vi.fn(async () => set({ side: "new" })),
    approval: async () => at,
    typeNumber: vi.fn(async () => set({})),
    confirm: vi.fn(async () => set({ step: "done" })),
    cancel: vi.fn(async () => {}),
    remove: vi.fn(async () => {}),
    seen: vi.fn(async () => {}),
    ...more,
  };
  return { port, set };
}

function show(port: RemotePort) {
  return render(
    <RemoteDevices
      port={port}
      t={t}
      title="devices"
      message={(error) => (error as Error).message}
      problem={(code) => code}
      formatDate={() => "the day"}
      link={({ children }) => <span>{children}</span>}
    />,
  );
}

const button = (name: string) => screen.findByRole("button", { name });
const use = () => screen.findByRole("switch", { name: "remote.use" });
// The screen reads the approval once a second.
const soon = { timeout: 3000 };

describe("the devices of remote use", () => {
  it("offers nothing to add to a PC that is in no list", async () => {
    show(fake(fresh).port);
    const web = await screen.findByRole("switch", { name: "remote.web" });
    expect(web).toHaveProperty("disabled", true);
    for (const name of [
      "remote.addPhone: remote.showQR",
      "remote.addPC: remote.byNumbers",
      "remote.addBrowser: remote.byNumbers",
    ]) {
      expect(await button(name)).toHaveProperty("disabled", true);
    }
    expect(screen.queryByRole("button", { name: "remote.newList" })).toBeNull();
  });

  it("begins a list where the account has none", async () => {
    const { port } = fake(fresh);
    show(port);
    await userEvent.click(await use());
    expect(port.turnOn).toHaveBeenCalledOnce();
  });

  it("waits for a device of the list where the account has one", async () => {
    let open = false;
    const { port } = fake(fresh, {
      elsewhere: async () => true,
      approvable: async () => open,
    });
    show(port);
    await userEvent.click(await use());
    expect(await screen.findByText("remote.waitOld")).toBeDefined();
    expect(port.join).not.toHaveBeenCalled();
    open = true;
    await screen.findByText("remote.oldPC", undefined, soon);
    expect(port.join).toHaveBeenCalledOnce();
    expect(port.turnOn).not.toHaveBeenCalled();
  });

  it("allows a device only once the person says so", async () => {
    const { port, set } = fake(listed, {
      typeNumber: vi.fn(async () =>
        set({
          step: "confirm",
          number: "706254",
          other: { name: "laptop", kind: "pc", role: "viewer" },
        }),
      ),
    });
    show(port);
    await userEvent.click(await button("remote.addPC: remote.byNumbers"));
    set({ step: "number" });
    await waitFor(
      () =>
        expect(screen.getByLabelText("remote.shownOnNew")).toHaveProperty(
          "disabled",
          false,
        ),
      soon,
    );
    await userEvent.type(screen.getByLabelText("remote.shownOnNew"), "482913");
    expect(port.typeNumber).toHaveBeenCalledWith("01", "482913");
    const next = await screen.findByRole(
      "button",
      { name: "remote.next" },
      soon,
    );
    expect(screen.getByLabelText("remote.shownOnNew").textContent).toBe(
      "482913",
    );
    await userEvent.click(next);
    expect(port.confirm).not.toHaveBeenCalled();
    const dialog = screen.getByRole("dialog");
    expect(dialog.textContent).toContain("remote.allowTitle");
    expect(dialog.querySelector("bdi")?.textContent).toBe("laptop");
    expect(dialog.textContent).not.toContain("remote.device");
    // The press that brought the question up does not answer it.
    const allow = await button("remote.allow");
    expect(allow).toHaveProperty("disabled", true);
    await waitFor(() => expect(allow).toHaveProperty("disabled", false), soon);
    await userEvent.click(allow);
    expect(port.confirm).toHaveBeenCalledWith("01");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("ends the approval the person cancels", async () => {
    const { port } = fake(listed);
    show(port);
    await userEvent.click(await button("remote.addBrowser: remote.byNumbers"));
    expect(await screen.findByText("remote.signInBrowser")).toBeDefined();
    await userEvent.click(await button("remote.cancel"));
    expect(port.cancel).toHaveBeenCalledOnce();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("removes a device only after asking", async () => {
    const { port } = fake(listed);
    show(port);
    await userEvent.click(await button("remote.remove: pocket"));
    expect(port.remove).not.toHaveBeenCalled();
    await userEvent.click(await button("remote.remove"));
    expect(port.remove).toHaveBeenCalledWith("bb");
  });

  it("says what kind of device it asks about, and nothing of a PC", async () => {
    for (const [other, word] of [
      [{ kind: "pc", role: "both" }, "new one"],
      [{ kind: "phone", role: "viewer" }, "remote.devicePhone"],
      [{ kind: "browser", role: "viewer" }, "remote.deviceBrowser"],
    ] as const) {
      const { port, set } = fake(listed);
      const shown = show(port);
      await userEvent.click(await button("remote.addPC: remote.byNumbers"));
      set({ step: "confirm", other: { name: "new one", ...other } });
      await waitFor(
        () => expect(screen.getByRole("dialog").textContent).toContain(word),
        soon,
      );
      expect(screen.getByRole("dialog").textContent).toContain("new one");
      expect(
        screen.getByRole("dialog").textContent?.includes("remote.device"),
      ).toBe(other.kind !== "pc");
      shown.unmount();
    }
  });

  // Reaches the question about a device by the numbers typed here.
  async function asked(more: Partial<RemotePort>) {
    const { port, set } = fake(listed, more);
    const shown = show(port);
    await userEvent.click(await button("remote.addPC: remote.byNumbers"));
    set({
      step: "confirm",
      other: { name: "laptop", kind: "pc", role: "both" },
    });
    const allow = await screen.findByRole(
      "button",
      { name: "remote.allow" },
      soon,
    );
    await waitFor(() => expect(allow).toHaveProperty("disabled", false), soon);
    return { port, set, allow, shown };
  }

  it("says why a password was refused and keeps the question", async () => {
    const { allow } = await asked({
      confirm: async () => {
        throw new Error("refused");
      },
    });
    await userEvent.click(allow);
    expect(await screen.findByText("refused")).toBeDefined();
    expect(screen.getByRole("button", { name: "remote.allow" })).toBeDefined();
  });

  it("drops the late answer of another approval", async () => {
    const { allow } = await asked({
      confirm: vi.fn(async () => approval({ id: "99", step: "done" })),
    });
    await userEvent.click(allow);
    expect(screen.getByRole("dialog")).toBeDefined();
  });

  it("stays where it is too late to cancel", async () => {
    await asked({
      cancel: async () => {
        throw new Error("signing");
      },
    });
    await userEvent.click(
      screen.getByRole("button", { name: "remote.cancel" }),
    );
    expect(await screen.findByText("signing")).toBeDefined();
    expect(screen.getByRole("dialog")).toBeDefined();
  });

  it("cancels an approval that the person leaves", async () => {
    const { port, shown } = await asked({});
    expect(port.cancel).not.toHaveBeenCalled();
    shown.unmount();
    expect(port.cancel).toHaveBeenCalledOnce();
  });

  it("says that too many numbers were wrong when trying again", async () => {
    let tries = 0;
    const { port, set } = fake(listed, {
      add: async () => {
        if (tries++) throw new Error("an hour");
        return approval({});
      },
    });
    show(port);
    await userEvent.click(await button("remote.addPC: remote.byNumbers"));
    set({ step: "ended", reason: "number" });
    await userEvent.click(
      await screen.findByRole("button", { name: "remote.again" }, soon),
    );
    expect(await screen.findByText("an hour")).toBeDefined();
  });

  it("marks a new device until the person presses for that one", async () => {
    const [self, phone] = listed.devices;
    const { port } = fake({
      ...listed,
      devices: [
        self!,
        { ...phone!, fresh: true },
        { ...phone!, id: "bb2", name: "slate", fresh: true },
        { ...phone!, id: "cc", name: "old tab", kind: "browser", left: true },
        { ...phone!, id: "dd", name: "idle", released: true },
      ],
    });
    show(port);
    expect(await screen.findAllByText(/^remote.fresh · /)).toHaveLength(2);
    expect(screen.getByText("remote.signedOut")).toBeDefined();
    expect(screen.getByText("remote.released")).toBeDefined();
    expect(port.seen).not.toHaveBeenCalled();
    await userEvent.click(await button("remote.seen: slate"));
    expect(port.seen).toHaveBeenCalledExactlyOnceWith("bb2");
  });

  it("turns web use on and says it is needed until then", async () => {
    const { port } = fake(listed);
    show(port);
    expect(await screen.findByText("remote.addBrowserNeedsWeb")).toBeDefined();
    await userEvent.click(screen.getByRole("switch", { name: "remote.web" }));
    expect(port.serveWeb).toHaveBeenCalledWith(true);
  });
});
