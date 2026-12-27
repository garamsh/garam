import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { BotScreenSetting } from "./BotScreenSetting";
import { botSettings } from "../testing/stubSettings";

afterEach(cleanup);

const withScreen = (screenSetting: { enabled: boolean; hosts: string[] }) => {
  const read = botSettings();
  read.settings.screen = screenSetting;
  return read;
};

test("saves the hosts of the browser one to a line, with the form's other settings as read", async () => {
  const read = withScreen({ enabled: false, hosts: ["news.example"] });
  const updateBot = vi.fn(async () => ({ afterCurrentUnsupported: false }));
  const changed = vi.fn();
  render(
    <BotScreenSetting
      core={{ readBot: async () => read, updateBot }}
      bot="reviewer"
      changed={changed}
    />,
  );
  const hosts = (await screen.findByLabelText(
    "Hosts, one on a line",
  )) as HTMLTextAreaElement;
  await waitFor(() => expect(hosts.value).toBe("news.example"));

  fireEvent.click(screen.getByLabelText("The bot may use its browser"));
  fireEvent.change(hosts, {
    target: { value: "news.example\n\n docs.example " },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  await waitFor(() => expect(updateBot).toHaveBeenCalledOnce());
  expect(updateBot).toHaveBeenCalledWith("reviewer", {
    ...read.settings,
    screen: { enabled: true, hosts: ["news.example", "docs.example"] },
  });
  expect(await screen.findByText("Saved.")).toBeDefined();
  expect(changed).toHaveBeenCalled();
});

test("says why a save was refused", async () => {
  const read = withScreen({ enabled: true, hosts: [] });
  render(
    <BotScreenSetting
      core={{
        readBot: async () => read,
        updateBot: async () => {
          throw new Error("file:// is not a host");
        },
      }}
      bot="reviewer"
      changed={() => {}}
    />,
  );
  await waitFor(() =>
    expect(
      (screen.getByLabelText("The bot may use its browser") as HTMLInputElement)
        .checked,
    ).toBe(true),
  );

  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  expect((await screen.findByRole("alert")).textContent).toContain(
    "file:// is not a host",
  );
});
