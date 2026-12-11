import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, expect, it, vi } from "vitest";

import { Advanced } from "./Advanced";
import type { Update } from "./hub";
import { UpdateNotice } from "./UpdateNotice";

const update = (over: Partial<Update> = {}): Update => ({
  current: "0.1.0",
  latest: "0.1.1",
  available: true,
  downloadUrl: "https://garam.sh/download",
  ...over,
});

const core = (answer: () => Promise<Update>) => ({
  checkUpdate: vi.fn(answer),
  openLink: vi.fn(),
});

beforeEach(() => localStorage.clear());

it("tells a newer version is out, opens garam.sh and says how to verify", async () => {
  const c = core(async () => update());
  render(<Advanced core={c} />);
  expect(
    await screen.findByText("garam 0.1.1 is available. You have 0.1.0."),
  ).toBeInTheDocument();
  expect(
    screen.getByText(/key fingerprint shown on the download page/),
  ).toBeInTheDocument();
  await userEvent.click(
    screen.getByRole("button", { name: "Download from garam.sh" }),
  );
  expect(c.openLink).toHaveBeenCalledWith("https://garam.sh/download");
});

it("says the app is current, and checks again on request", async () => {
  const c = core(async () => update({ available: false, latest: "0.1.0" }));
  render(<Advanced core={c} />);
  expect(
    await screen.findByText("garam 0.1.0 is the newest version."),
  ).toBeInTheDocument();
  await userEvent.click(screen.getByRole("button", { name: "Check now" }));
  await waitFor(() => expect(c.checkUpdate).toHaveBeenCalledTimes(2));
});

it("says a development build asks nothing", async () => {
  render(
    <Advanced
      core={core(async () =>
        update({ current: "", available: false, latest: "" }),
      )}
    />,
  );
  expect(await screen.findByText(/development build/)).toBeInTheDocument();
});

it("reports a check that failed", async () => {
  render(
    <Advanced
      core={core(async () => {
        throw new Error("garam.sh answered 503");
      })}
    />,
  );
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "garam.sh answered 503",
  );
});

it("asks nothing once the check is turned off, and keeps it off", async () => {
  const c = core(async () => update());
  const { unmount } = render(<Advanced core={c} />);
  await screen.findByText(/is available/);
  await userEvent.click(
    screen.getByRole("checkbox", { name: "Check garam.sh for a new version" }),
  );
  expect(screen.queryByText(/is available/)).toBeNull();
  const calls = c.checkUpdate.mock.calls.length;
  unmount();
  const again = core(async () => update());
  render(<UpdateNotice core={again} />);
  expect(screen.queryByRole("status")).toBeNull();
  expect(again.checkUpdate).not.toHaveBeenCalled();
  expect(calls).toBe(1);
});

it("shows a notice for a new version and lets the person put it off", async () => {
  const c = core(async () => update());
  render(<UpdateNotice core={c} />);
  expect(
    await screen.findByText("garam 0.1.1 is available."),
  ).toBeInTheDocument();
  await userEvent.click(screen.getByRole("button", { name: "Download" }));
  expect(c.openLink).toHaveBeenCalledWith("https://garam.sh/download");
  await userEvent.click(screen.getByRole("button", { name: "Later" }));
  expect(screen.queryByText("garam 0.1.1 is available.")).toBeNull();
});

it("says nothing when no newer version exists or the check fails", async () => {
  const { unmount } = render(
    <UpdateNotice core={core(async () => update({ available: false }))} />,
  );
  await waitFor(() => expect(screen.queryByRole("status")).toBeNull());
  unmount();
  render(
    <UpdateNotice
      core={core(async () => {
        throw new Error("down");
      })}
    />,
  );
  await waitFor(() => expect(screen.queryByRole("status")).toBeNull());
});
