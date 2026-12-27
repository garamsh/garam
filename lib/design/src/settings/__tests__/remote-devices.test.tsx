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
    { id: "aa", name: "desk", kind: "pc", self: true, added: 1, by: "" },
    {
      id: "bb",
      name: "pocket",
      kind: "phone",
      self: false,
      added: 1,
      by: "desk",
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
          other: { name: "laptop", kind: "pc" },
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
    expect(port.typeNumber).toHaveBeenCalledWith("482913");
    await userEvent.click(
      await screen.findByRole("button", { name: "remote.next" }, soon),
    );
    expect(port.confirm).not.toHaveBeenCalled();
    await userEvent.click(await button("remote.allow"));
    expect(port.confirm).toHaveBeenCalledOnce();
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

  it("turns web use on and says it is needed until then", async () => {
    const { port } = fake(listed);
    show(port);
    expect(await screen.findByText("remote.addBrowserNeedsWeb")).toBeDefined();
    await userEvent.click(screen.getByRole("switch", { name: "remote.web" }));
    expect(port.serveWeb).toHaveBeenCalledWith(true);
  });
});
