import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { App } from "./App";
import { stubAccount } from "./stubAccount";
import type { Core, DaemonStart, Listing } from "./place";

afterEach(cleanup);

const DOWN: Listing = { state: "down", detail: "connect: no such file" };

function coreOf(listing: Listing, over: Partial<Core> = {}): Core {
  return {
    ...stubAccount,
    listBots: async () => listing,
    startService: async () => ({ outcome: "started", detail: "" }),
    onOpenBot: () => () => {},
    copy: async () => {},
    stop: async () => ({ afterCurrentUnsupported: false }),
    start: async () => {},
    restart: async () => {},
    openLink: () => {},
    ...over,
  };
}

async function show(core: Core) {
  render(<App core={core} />);
  return (await screen.findByRole("heading", { level: 1 })).textContent;
}

const press = (name: string) =>
  act(async () => {
    fireEvent.click(screen.getByRole("button", { name }));
  });

test("says the service is down and that no work is lost", async () => {
  expect(await show(coreOf(DOWN))).toBe("Bots on this PC aren’t running");
  expect(screen.getByText(/no work is lost/)).toBeDefined();
  expect(screen.queryByText(/connect: no such file/)).toBeNull();

  await press("What happened?");

  expect(screen.getByText("connect: no such file")).toBeDefined();
});

test("starts the service and reads the place again", async () => {
  const listBots = vi
    .fn<() => Promise<Listing>>()
    .mockResolvedValueOnce(DOWN)
    .mockResolvedValue({ state: "read", bots: [] });
  await show(coreOf(DOWN, { listBots }));

  await press("Start the service");

  expect(await screen.findByText("No bots on this PC yet")).toBeDefined();
});

test.each<[DaemonStart, string]>([
  [
    { outcome: "noPkexec", detail: "" },
    "This PC can’t ask for your password here.",
  ],
  [{ outcome: "refused", detail: "" }, "The password was not accepted."],
  [
    { outcome: "failed", detail: "Unit not found." },
    "The service did not start: Unit not found.",
  ],
])("offers the command to copy after %o", async (answer, why) => {
  const copy = vi.fn(async () => {});
  await show(coreOf(DOWN, { startService: async () => answer, copy }));

  await press("Start the service");
  await press("Copy");

  expect(screen.getByRole("alert").textContent).toBe(
    `${why} You can start it from a terminal:`,
  );
  expect(copy).toHaveBeenCalledWith(
    "sudo systemctl start garam-bot-daemon.service",
  );
});

test("gives the commands that admit the account", async () => {
  const copy = vi.fn(async () => {});
  const core = coreOf(
    { state: "notAdmitted", detail: "permission denied", user: "mira" },
    { copy },
  );

  expect(await show(core)).toBe("Your account can’t see this PC’s bots");
  expect(screen.getByText(/log out and in/)).toBeDefined();
  await press("Copy");

  expect(copy).toHaveBeenCalledWith(
    "sudo usermod -aG garam-bot-users mira\nsudo systemctl restart garam-bot-daemon.service",
  );
});

test("says where a command could not be copied", async () => {
  const copy = async () => {
    throw new Error("no clipboard");
  };
  await show(
    coreOf({ state: "notAdmitted", detail: "", user: "mira" }, { copy }),
  );

  await press("Copy");

  expect(screen.getByRole("button", { name: "Couldn’t copy" })).toBeDefined();
});

test.each([
  [false, "Update garam to see this PC", "garam-desktop"],
  [true, "Update the garam bot service to see this PC", "garam-bot-daemon"],
])(
  "says what to update where the daemon is older: %s",
  async (daemonOlder, title, packageName) => {
    const core = coreOf({
      state: "unsupported",
      detail: "it serves [v1alpha1 1.0.0]",
      daemonOlder,
    });

    expect(await show(core)).toBe(title);
    expect(screen.getByText(packageName)).toBeDefined();
    expect(screen.getByText(/Your bots keep working/)).toBeDefined();
  },
);

test("opens the screen of the bot a notification names", async () => {
  let open = (_: string) => {};
  const core = coreOf(
    {
      state: "read",
      bots: [
        {
          name: "tester",
          role: "",
          stopped: false,
          stopping: false,
          activity: { finished: [] },
          fault: "",
        },
      ],
    },
    {
      onOpenBot: (callback) => {
        open = callback;
        return () => {};
      },
    },
  );
  await show(core);

  act(() => open("tester"));

  expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("tester");
});
