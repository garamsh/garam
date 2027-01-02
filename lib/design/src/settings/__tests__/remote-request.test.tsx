import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { RemoteRequestWindow } from "../remote-request";
import type {
  RemoteApproval,
  RemotePort,
  RemoteRequest,
  RemoteRequestPort,
} from "../remote-port";

const t = (word: string, values?: Record<string, string>) =>
  [word, ...Object.values(values ?? {})].join(" ");

const approval = (next: Partial<RemoteApproval>): RemoteApproval => ({
  id: "01",
  side: "listed",
  way: "qr",
  step: "other",
  qr: ["10", "01"],
  number: "",
  reason: "",
  ends: Date.now() + 120_000,
  ...next,
});

// A port whose request and approval are what the test last put there.
function fake(request?: RemoteRequest) {
  let asked = request;
  let at: RemoteApproval | undefined;
  const requests: RemoteRequestPort = {
    request: async () => asked,
    onRequest: () => () => {},
    accept: vi.fn(async () => (at = approval({}))),
    close: vi.fn(async () => {
      asked = undefined;
    }),
    takes: async () => true,
    take: async () => {},
  };
  const port = {
    requests,
    approval: async () => at,
    confirm: vi.fn(async () => (at = approval({ step: "done" }))),
  } as unknown as RemotePort;
  const set = (next: Partial<RemoteApproval>) => (at = approval(next));
  return { port, requests, set };
}

const show = (port: RemotePort) =>
  render(
    <RemoteRequestWindow
      port={port}
      t={t}
      message={(error) => (error as Error).message}
    />,
  );

const button = (name: string) => screen.findByRole("button", { name });
// The window reads the approval once a second.
const soon = { timeout: 3000 };

describe("the window a phone's request opens", () => {
  it("is not there with no request", async () => {
    show(fake().port);
    await Promise.resolve();
    expect(screen.queryByRole("region")).toBeNull();
  });

  it("shows the code at once with remote use on, and takes no focus", async () => {
    const { port, requests } = fake({ id: "a", name: "pocket", on: true });
    render(<input aria-label="draft" autoFocus />);
    show(port);
    expect(await screen.findByText("remote.requestScan")).toBeDefined();
    expect(
      screen.getByRole("region", { name: "remote.requestTitle pocket" }),
    ).toBeDefined();
    expect(requests.accept).toHaveBeenCalledOnce();
    expect(document.activeElement).toBe(screen.getByLabelText("draft"));
  });

  it("names a phone that has no name", async () => {
    show(fake({ id: "a", name: "", on: true }).port);
    expect(
      await screen.findByRole("region", {
        name: "remote.requestTitle remote.requestPhone",
      }),
    ).toBeDefined();
  });

  it("asks before it turns remote use on", async () => {
    const { port, requests } = fake({ id: "a", name: "pocket", on: false });
    show(port);
    const on = await button("remote.requestOn");
    expect(requests.accept).not.toHaveBeenCalled();
    await userEvent.click(on);
    expect(await screen.findByText("remote.requestScan")).toBeDefined();
  });

  it("adds the phone only once the person allows it", async () => {
    const { port, set } = fake({ id: "a", name: "pocket", on: true });
    show(port);
    await screen.findByText("remote.requestScan");
    set({
      step: "confirm",
      other: { name: "pocket", kind: "phone", role: "viewer" },
    });
    const allow = await screen.findByRole(
      "button",
      { name: "remote.allow" },
      soon,
    );
    expect(port.confirm).not.toHaveBeenCalled();
    await userEvent.click(allow);
    expect(await screen.findByText("remote.requestAdded")).toBeDefined();
  });

  it("closes, and can turn requests off", async () => {
    const { port, requests } = fake({ id: "a", name: "pocket", on: true });
    show(port);
    await userEvent.click(await button("remote.requestNever"));
    expect(requests.close).toHaveBeenCalledWith("a", true);
    await waitFor(() => expect(screen.queryByRole("region")).toBeNull());
  });
});
