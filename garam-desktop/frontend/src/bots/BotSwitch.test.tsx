import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { BotSwitch } from "./BotSwitch";
import { LanguageProvider } from "../i18n";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

test("shows a bot that garam answers for as on and switches it off", async () => {
  const setBotOn = vi.fn(async (_bot: string, on: boolean) => ({
    declared: true,
    on,
  }));
  render(
    <BotSwitch
      core={{ botSwitch: async () => ({ declared: true, on: true }), setBotOn }}
      bot="ada"
    />,
  );

  const on = await screen.findByRole("switch", { name: "On" });
  expect((on as HTMLInputElement).checked).toBe(true);
  fireEvent.click(on);

  await waitFor(() => expect((on as HTMLInputElement).checked).toBe(false));
  expect(setBotOn).toHaveBeenCalledWith("ada", false);
});

test("shows a switched-off bot as off and switches it on", async () => {
  const setBotOn = vi.fn(async (_bot: string, on: boolean) => ({
    declared: true,
    on,
  }));
  render(
    <BotSwitch
      core={{
        botSwitch: async () => ({ declared: true, on: false }),
        setBotOn,
      }}
      bot="ada"
    />,
  );

  const off = await screen.findByRole("switch", { name: "On" });
  expect((off as HTMLInputElement).checked).toBe(false);
  fireEvent.click(off);

  await waitFor(() => expect((off as HTMLInputElement).checked).toBe(true));
  expect(setBotOn).toHaveBeenCalledWith("ada", true);
});

test("shows no switch for a bot garam holds none for", async () => {
  const botSwitch = vi.fn(async () => ({ declared: false, on: false }));
  render(<BotSwitch core={{ botSwitch, setBotOn: vi.fn() }} bot="ada" />);

  await waitFor(() => expect(botSwitch).toHaveBeenCalled());
  expect(screen.queryByRole("switch")).toBeNull();
  expect(screen.queryByRole("alert")).toBeNull();
});

test("keeps the switch as it was and says why where garam refuses the change", async () => {
  render(
    <BotSwitch
      core={{
        botSwitch: async () => ({ declared: true, on: true }),
        setBotOn: async () => {
          throw new Error("garam is down");
        },
      }}
      bot="ada"
    />,
  );

  const on = await screen.findByRole("switch", { name: "On" });
  fireEvent.click(on);

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t switch it: garam is down",
  );
  expect((on as HTMLInputElement).checked).toBe(true);
});

test("says where the switch cannot be read", async () => {
  render(
    <BotSwitch
      core={{
        botSwitch: async () => {
          throw new Error("sign in first");
        },
        setBotOn: vi.fn(),
      }}
      bot="ada"
    />,
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read the switch: sign in first",
  );
  expect(screen.queryByRole("switch")).toBeNull();
});

test("words the switch in Korean", async () => {
  localStorage.setItem("garam-desktop:language", "ko");
  render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      <BotSwitch
        core={{
          botSwitch: async () => ({ declared: true, on: true }),
          setBotOn: vi.fn(),
        }}
        bot="ada"
      />
    </LanguageProvider>,
  );

  await screen.findByRole("switch", { name: "켜짐" });
});

test("says garam does not hold a bot it holds none for", async () => {
  render(
    <BotSwitch
      core={{
        botSwitch: async () => ({ declared: false, on: false }),
        setBotOn: async (_bot, on) => ({ declared: true, on }),
      }}
      bot="ada"
    />,
  );

  await screen.findByText("garam doesn’t hold this bot yet.");
  expect(screen.queryByRole("switch")).toBeNull();
});

test("says nothing of a switch with nobody signed in", async () => {
  const botSwitch = vi.fn(async () => ({
    declared: false,
    on: false,
    signedOut: true,
  }));
  const { container } = render(
    <BotSwitch core={{ botSwitch, setBotOn: vi.fn() }} bot="ada" />,
  );

  await act(async () => {
    await botSwitch.mock.results[0]?.value;
  });
  expect(container.textContent).toBe("");
});
