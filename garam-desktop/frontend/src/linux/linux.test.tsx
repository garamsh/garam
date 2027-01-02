import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { BotList } from "../bots/BotList";
import { BotsContent } from "../bots/BotsContent";
import type { Holds, LinuxPort, Status } from "../core/linux";
import { type FarBot, FarsContext } from "../far/useFars";
import { type Platform, PlatformContext } from "../lib/platform";
import { InSettings } from "../settings/InSettings";
import { stubCore } from "../testing/stubCore";
import { LinuxRows } from "./LinuxRows";
import { linuxEn } from "./messages.linux.en";
import { linuxKo } from "./messages.linux.ko";
import { SetupBots } from "./SetupBots";
import { useHasLinux } from "./useLinux";
import { Wipe } from "./Wipe";
import { roomOf, sizeOf } from "./words";

afterEach(cleanup);

const status = (over: Partial<Status> = {}): Status => ({
  state: "notReady",
  got: 0,
  total: 0,
  reason: "",
  download: 165_000_000,
  need: 165_000_000,
  more: 0,
  older: false,
  stuck: false,
  left: null,
  short: "",
  ...over,
});

const holds = (over: Partial<Holds> = {}): Holds => ({
  work: 2_000_000_000,
  logins: 3_000_000,
  system: 700_000_000,
  organizations: 0,
  ...over,
});

// A space that says what the test last put in it.
const space = (first: Status) => {
  const now = {
    status: first,
    holds: holds(),
    disk: { size: 0, choices: null as number[] | null, growing: false },
  };
  const port = {
    status: vi.fn(async () => now.status),
    setUp: vi.fn(async () => {}),
    cancel: vi.fn(async () => {}),
    login: vi.fn(async () => "on"),
    setLogin: vi.fn(async () => {}),
    openLoginSettings: vi.fn(async () => {}),
    holds: vi.fn(async () => now.holds),
    removeAll: vi.fn(async () => {}),
    disk: vi.fn(async () => now.disk),
    grow: vi.fn(async () => {}),
    signInAnew: vi.fn(async () => {}),
    oldLogins: vi.fn(
      async () => [] as { name: string; at: string; bytes: number }[],
    ),
    removeOldLogins: vi.fn(async () => {}),
  } satisfies LinuxPort;
  return { now, port };
};

const inSettings = (node: ReactNode) => render(<InSettings>{node}</InSettings>);

const press = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));

describe("the screen before the first bot", () => {
  it("says what is downloaded, and starts on a press", async () => {
    const { port } = space(status());
    render(<SetupBots port={port} />);
    expect(await screen.findByText(/You download 165\sMB, once/)).toBeDefined();
    press("Set up");
    expect(port.setUp).toHaveBeenCalledOnce();
  });

  it("shows how much came, and stops on a press alone", async () => {
    const { port } = space(
      status({ state: "downloading", got: 41_000_000, total: 165_000_000 }),
    );
    const { unmount } = render(<SetupBots port={port} />);
    expect(await screen.findByText(/41\sMB of 165\sMB/)).toBeDefined();
    expect(screen.getByRole("progressbar").getAttribute("aria-valuenow")).toBe(
      "25",
    );
    // Going elsewhere leaves the download going.
    unmount();
    expect(port.cancel).not.toHaveBeenCalled();
    render(<SetupBots port={port} />);
    await screen.findByRole("progressbar");
    press("Stop");
    expect(port.cancel).toHaveBeenCalledOnce();
  });

  it.each([
    ["offline", linuxEn["linux.offline"]],
    ["unverified", linuxEn["linux.unverified"]],
    ["appTooOld", linuxEn["linux.appTooOld"]],
    ["notStarted", linuxEn["linux.notStarted"]],
  ])("says what to do when it failed: %s", async (reason, words) => {
    const { port } = space(status({ state: "failed", reason }));
    render(<SetupBots port={port} />);
    expect((await screen.findByRole("alert")).textContent).toBe(words);
    press("Try again");
    expect(port.setUp).toHaveBeenCalledOnce();
  });

  it("says that the space did not stop, with nothing to press", async () => {
    const { port } = space(status({ state: "failed", reason: "notEnded" }));
    render(<SetupBots port={port} />);
    expect((await screen.findByRole("alert")).textContent).toBe(
      linuxEn["linux.notEnded"],
    );
    expect(screen.queryByRole("button")).toBeNull();
    cleanup();
    inSettings(<LinuxRows port={port} />);
    await screen.findByText(linuxEn["linux.notEnded"]);
    expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
  });

  it("says how much more room is wanted", async () => {
    const { port } = space(
      status({ state: "failed", reason: "space", more: 1 }),
    );
    render(<SetupBots port={port} />);
    expect((await screen.findByRole("alert")).textContent).toMatch(
      /Free up 1\sMB more/,
    );
  });

  it("offers a new sign-in where the old one cannot be opened", async () => {
    const { port } = space(status({ state: "failed", reason: "otherKey" }));
    render(<SetupBots port={port} />);
    await screen.findByText(linuxEn["linux.shutTitle"]);
    expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
    press("Sign in anew");
    expect(port.signInAnew).toHaveBeenCalledOnce();
  });

  it("offers nothing to press while all of it is removed", async () => {
    const { port } = space(status({ state: "removing" }));
    render(<SetupBots port={port} />);
    await screen.findByText("Deleting…");
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("says what a removal left, and tries it again", async () => {
    const { port } = space(
      status({ state: "removing", stuck: true, left: ["Jin"] }),
    );
    render(<SetupBots port={port} />);
    expect((await screen.findByRole("alert")).textContent).toContain("Jin");
    press("Try again");
    expect(port.removeAll).toHaveBeenCalledOnce();
  });
});

describe("removing all", () => {
  it("shows what there is, and removes only once confirmed", async () => {
    const { now, port } = space(status({ state: "ready" }));
    now.holds = holds({ organizations: 2 });
    inSettings(<Wipe port={port} />);
    fireEvent.click(
      await screen.findByRole("button", { name: "Delete everything" }),
    );
    await screen.findByRole("alertdialog");
    expect(screen.getByText(/2 of your organizations’ bots/)).toBeDefined();
    expect(screen.getByText(/2\.0\sGB/)).toBeDefined();
    expect(port.removeAll).not.toHaveBeenCalled();
    press("Delete everything");
    expect(port.removeAll).toHaveBeenCalledOnce();
  });

  it("says nothing of organizations that had no bot here", async () => {
    const { port } = space(status({ state: "ready" }));
    inSettings(<Wipe port={port} />);
    fireEvent.click(
      await screen.findByRole("button", { name: "Delete everything" }),
    );
    await screen.findByRole("alertdialog");
    expect(screen.queryByText(/organizations’ bots/)).toBeNull();
  });

  it("cannot be pressed again while it runs, opened anew too", async () => {
    const { port } = space(status({ state: "removing" }));
    const first = inSettings(<Wipe port={port} />);
    for (let time = 0; time < 2; time++) {
      await screen.findByText("Deleting…");
      const button = screen.getByRole("button", { name: "Delete everything" });
      expect((button as HTMLButtonElement).disabled).toBe(true);
      if (time === 0) {
        first.unmount();
        inSettings(<Wipe port={port} />);
      }
    }
  });

  it("names three bots of those left, and counts the others", async () => {
    const { port } = space(
      status({
        state: "removing",
        stuck: true,
        left: ["Ada", "Bo", "Cy", "Di", "Ed"],
      }),
    );
    inSettings(<Wipe port={port} />);
    expect((await screen.findByRole("alert")).textContent).toBe(
      "Not everything was deleted. Bots left: Ada, Bo, Cy and 2 more. Try again.",
    );
    press("Try again");
    expect(port.removeAll).toHaveBeenCalledOnce();
  });

  it("is not offered where there is nothing", async () => {
    const { port } = space(status());
    inSettings(<Wipe port={port} />);
    await waitFor(() => expect(port.status).toHaveBeenCalled());
    expect(screen.queryByRole("button")).toBeNull();
  });
});

describe("the rows in Settings", () => {
  it("offers to open the system's settings where macOS blocks", async () => {
    const { port } = space(status({ state: "ready" }));
    port.login.mockResolvedValue("blocked");
    inSettings(<LinuxRows port={port} />);
    await screen.findByText(linuxEn["linux.keepBlocked"]);
    press("Open System Settings");
    expect(port.openLoginSettings).toHaveBeenCalledOnce();
  });

  it("turns the start at log-in off", async () => {
    const { port } = space(status({ state: "ready" }));
    inSettings(<LinuxRows port={port} />);
    fireEvent.click(await screen.findByRole("switch"));
    expect(port.setLogin).toHaveBeenCalledWith(false);
  });

  it("removes a sign-in set aside on a press", async () => {
    const { port } = space(status({ state: "ready" }));
    port.oldLogins.mockResolvedValue([
      { name: "old-1", at: "2026-12-30T00:00:00Z", bytes: 4_000_000 },
    ]);
    inSettings(<LinuxRows port={port} />);
    fireEvent.click(await screen.findByRole("button", { name: "Delete" }));
    expect(port.removeOldLogins).toHaveBeenCalledWith("old-1");
  });

  it("says nothing of its own while all of it is removed", async () => {
    const { port } = space(status({ state: "removing" }));
    const { container } = inSettings(<LinuxRows port={port} />);
    await waitFor(() => expect(port.status).toHaveBeenCalled());
    expect(container.textContent).toBe("");
  });
});

it("knows which computer has the space", () => {
  function Has() {
    return <>{String(useHasLinux())}</>;
  }
  const has = (platform: Platform) => {
    const { container, unmount } = render(
      <PlatformContext value={platform}>
        <Has />
      </PlatformContext>,
    );
    const said = container.textContent;
    unmount();
    return said;
  };
  const mac = { os: "darwin", botsHere: false } as const;
  expect(has({ ...mac, noBots: "notSetUp" })).toBe("true");
  expect(
    has({ os: "darwin", botsHere: true, noBots: "", botsApart: true }),
  ).toBe("true");
  expect(has({ ...mac, noBots: "chip" })).toBe("false");
  expect(has({ os: "windows", botsHere: false, noBots: "notSetUp" })).toBe(
    "false",
  );
});

it("writes sizes in whole megabytes, never less room than wanted", () => {
  expect(sizeOf(165_400_000)).toBe("165\u00a0MB");
  expect(sizeOf(1_240_000_000)).toBe("1.2\u00a0GB");
  expect(roomOf(1)).toBe("1\u00a0MB");
  expect(roomOf(11_067_418_240)).toBe("12\u00a0GB");
});

it("does not name the operating system of the space", () => {
  for (const words of [...Object.values(linuxKo), ...Object.values(linuxEn)])
    expect(words).not.toMatch(/리눅스|Linux/i);
});

describe("the list of bots of a Mac that has the space to set up", () => {
  const notSetUp: Platform = {
    os: "darwin",
    botsHere: false,
    noBots: "notSetUp",
  };

  it("sets this Mac up from the line above another PC's bots", async () => {
    const { port } = space(status());
    const far = {
      id: "far:desk:mira",
      pc: { ID: "desk", Name: "Desk" },
      bot: { ID: "mira", Name: "mira", Look: "" },
    } as unknown as FarBot;
    render(
      <PlatformContext value={notSetUp}>
        <FarsContext value={{ pcs: [], bots: [far], lost: [], offered: true }}>
          <BotList
            core={{ ...stubCore(), linux: port }}
            bots={[]}
            open={() => {}}
            newBot={() => {}}
            changed={() => {}}
            paused={() => {}}
            chat={() => {}}
          />
        </FarsContext>
      </PlatformContext>,
    );
    expect(
      await screen.findByText("Get this PC ready for bots too"),
    ).toBeDefined();
    expect(screen.getByText(/You download 165\sMB, once/)).toBeDefined();
    press("Set up");
    expect(port.setUp).toHaveBeenCalledOnce();
  });

  it("keeps the margin of the screens that are not the preparing one", async () => {
    const { port } = space(status());
    const drawn = (state: "down" | "unsupported") => (
      <PlatformContext
        value={{ os: "darwin", botsHere: true, noBots: "", botsApart: true }}
      >
        <BotsContent
          state={
            {
              blocked: { state, detail: "", daemonOlder: true },
              busy: false,
            } as never
          }
          retry={() => {}}
          core={{ ...stubCore(), linux: port }}
          setOpen={() => {}}
          paused={() => {}}
          admitAsked={{ current: true }}
          newBot={() => {}}
          chat={() => {}}
        />
      </PlatformContext>
    );
    const { container, rerender } = render(drawn("unsupported"));
    expect(container.firstElementChild?.className).toContain("md:px-10");
    rerender(drawn("down"));
    await screen.findByRole("button", { name: "Set up" });
    expect(container.firstElementChild?.className).not.toContain("md:px-10");
  });
});

describe("a Mac whose disk is filling", () => {
  const apart: Platform = {
    os: "darwin",
    botsHere: true,
    noBots: "",
    botsApart: true,
  };
  const far = {
    id: "far:desk:mira",
    pc: { ID: "desk", Name: "Desk" },
    bot: { ID: "mira", Name: "mira", Look: "" },
  } as unknown as FarBot;
  const drawn = (port: LinuxPort, bots: FarBot[]) =>
    render(
      <PlatformContext value={apart}>
        <FarsContext value={{ pcs: [], bots, lost: [], offered: true }}>
          <BotsContent
            state={{
              blocked: { state: "down", detail: "" } as never,
              busy: false,
            }}
            core={{ ...stubCore(), linux: port }}
            retry={() => {}}
            setOpen={() => {}}
            paused={() => {}}
            admitAsked={{ current: false }}
            newBot={() => {}}
            chat={() => {}}
          />
        </FarsContext>
      </PlatformContext>,
    );

  it("says that new work does not start, and how much to free", async () => {
    const { port } = space(
      status({ state: "ready", short: "low", more: 3_100_000_000 }),
    );
    inSettings(<LinuxRows port={port} />);
    expect(
      await screen.findByText(/new work.*Free up 4\sGB more/),
    ).toBeDefined();
  });

  it("says that the bots are off while the space is up", async () => {
    const { port } = space(status({ state: "ready", short: "held", more: 1 }));
    inSettings(<LinuxRows port={port} />);
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain(linuxEn["linux.full"]);
  });

  it("lists another PC's bots under the line while the space is off", async () => {
    const { port } = space(status({ state: "full", more: 1 }));
    drawn(port, [far]);
    expect(await screen.findByText(linuxEn["linux.full"])).toBeDefined();
    expect(screen.getByText("mira")).toBeDefined();
    expect(screen.queryByRole("button", { name: "New bot" })).toBeNull();
  });

  it("stands the line alone where no other PC has a bot", async () => {
    const { port } = space(status({ state: "full", more: 1 }));
    drawn(port, []);
    expect(await screen.findByText(linuxEn["linux.full"])).toBeDefined();
    expect(screen.queryByRole("table")).toBeNull();
  });
});

// jsdom has neither, and the list of a Select asks for both.
Element.prototype.hasPointerCapture = () => false;
Element.prototype.scrollIntoView = () => {};

describe("the size of the disk the bots work on", () => {
  const GIB = 1024 ** 3;
  const disk = (choices: number[] | null, growing = false) => ({
    size: 64 * GIB,
    choices: choices && choices.map((n) => n * GIB),
    growing,
  });
  const drawn = (of: ReturnType<typeof disk>) => {
    const made = space(status({ state: "ready" }));
    made.now.disk = of;
    inSettings(<LinuxRows port={made.port} />);
    return made.port;
  };

  it("makes it larger only once that is confirmed", async () => {
    const port = drawn(disk([96, 128]));
    const box = await screen.findByRole("combobox", {
      name: linuxEn["linux.max"],
    });
    expect(box.textContent).toContain("64 GB");
    fireEvent.click(box);
    fireEvent.click(await screen.findByRole("option", { name: "128 GB" }));
    const asked = await screen.findByRole("alertdialog");
    expect(asked.textContent).toContain("128 GB");
    expect(asked.textContent).toContain("64 GB");
    expect(port.grow).not.toHaveBeenCalled();
    fireEvent.click(
      screen.getByRole("button", { name: linuxEn["linux.maxGrow"] }),
    );
    expect(port.grow).toHaveBeenCalledWith(128 * GIB);
  });

  it("offers nothing where the PC has no room for more", async () => {
    drawn(disk(null));
    expect(await screen.findByText(linuxEn["linux.maxNone"])).toBeDefined();
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(screen.getByText("64 GB")).toBeDefined();
  });

  it("says that it is being made larger, and holds the choice", async () => {
    drawn(disk([128], true));
    expect(await screen.findByText(linuxEn["linux.growing"])).toBeDefined();
    expect(screen.getByRole("combobox").hasAttribute("disabled")).toBe(true);
  });
});
