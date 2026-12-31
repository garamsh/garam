import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { stubLocalStorage } from "@garam/design/testing/storage";

import { App } from "./App";
import { LINUX, type Platform, PlatformContext } from "./lib/platform";
import { toMenu } from "./testing/shellTesting";
import { stubCore } from "./testing/stubCore";

stubLocalStorage();

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const MAC: Platform = { os: "darwin", botsHere: false, noBots: "notYet" };
const WINDOWS: Platform = { os: "windows", botsHere: false, noBots: "notYet" };

// What only a PC that runs bots may say: the commands and the names of
// Linux, and every way to make or keep a bot here.
const OF_BOTS = [
  /systemctl|pkexec|sudo |curl |GNOME|Secret Service/,
  /Name your first bot|New bot|Create bot/,
  /Developer mode|Bot service|Where bots work|Bot limits|Groups/,
  /AI accounts|Connectors|Automations|Your bots run on this/,
];

const clean = () => {
  const said = [...document.body.querySelectorAll("*")]
    .flatMap((one) => [
      one.getAttribute("aria-label") ?? "",
      one.getAttribute("title") ?? "",
    ])
    .concat(document.body.textContent ?? "")
    .join("\n");
  for (const words of OF_BOTS) expect(said).not.toMatch(words);
};

const openSettings = () =>
  fireEvent.click(screen.getByRole("button", { name: "Settings" }));

// A core of a computer with no daemon, which counts what asks for one.
function noDaemon() {
  const asked = vi.fn(async (): Promise<never> => {
    throw new Error("this computer runs no daemon");
  });
  const core = stubCore({
    listBots: asked,
    daemonStatus: asked,
    login: asked,
    startService: asked,
    leftFolders: asked,
    screenActivity: asked,
  });
  return { core, asked };
}

const show = (platform: Platform, core = stubCore()) =>
  render(
    <PlatformContext.Provider value={platform}>
      <App core={core} />
    </PlatformContext.Provider>,
  );

test.each([
  ["a Mac", MAC, "Bots can’t run on this Mac yet."],
  ["Windows", WINDOWS, "Bots can’t run on this PC yet."],
])(
  "%s says why once, and offers nothing of bots",
  async (_, on, why) => {
    const { core, asked } = noDaemon();
    show(on, core);
    // It opens on the person's documents, not on making a first bot.
    await screen.findByRole("heading", { name: "My documents" });
    clean();

    toMenu("My bots");
    expect(await screen.findByText(why)).toBeTruthy();
    // No count of bots where there can be none.
    expect(screen.queryByText("0")).toBeNull();
    clean();

    toMenu("Chat");
    expect(await screen.findByText(why)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "New chat" })).toBeNull();
    clean();

    toMenu("Inbox");
    await waitFor(() =>
      expect(screen.queryByRole("button", { name: "New message" })).toBeNull(),
    );
    clean();

    openSettings();
    await screen.findByRole("navigation", { name: "Settings" });
    clean();
    fireEvent.click(screen.getByRole("button", { name: "This computer" }));
    await screen.findByRole("heading", { name: "Updates" });
    clean();

    expect(asked).not.toHaveBeenCalled();
  },
  30_000,
);

// The same walk on a PC that runs bots meets what the words above name,
// so the test above fails where botsHere is true.
test("a PC that runs bots offers them", async () => {
  show(LINUX);
  expect(await screen.findByText("Name your first bot")).toBeTruthy();
  expect(() => clean()).toThrow();
  openSettings();
  await screen.findByRole("navigation", { name: "Settings" });
  expect(screen.getByRole("button", { name: "AI accounts" })).toBeTruthy();
});
