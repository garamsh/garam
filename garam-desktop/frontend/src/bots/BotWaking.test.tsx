import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { BotWaking } from "./BotWaking";

const core = (barrier: string) => ({
  botWaking: async () => ({ barrier, on: true }),
  setBotWaking: vi.fn(async () => {}),
});

describe("BotWaking", () => {
  afterEach(cleanup);

  it("is on from the start and turns off", async () => {
    const one = core("");
    render(<BotWaking core={one} bot="mira" />);

    const toggle = await screen.findByRole("switch", {
      name: "My other bots",
    });
    expect(toggle.getAttribute("aria-checked")).toBe("true");
    fireEvent.click(toggle);

    await waitFor(() =>
      expect(toggle.getAttribute("aria-checked")).toBe("false"),
    );
    expect(one.setBotWaking).toHaveBeenCalledWith("mira", false);
  });

  it.each([
    ["registered", "Registered with an organization"],
    ["notIsolated", "Runs without isolation"],
  ])("gives a %s bot the reason and no switch", async (barrier, title) => {
    render(<BotWaking core={core(barrier)} bot="mira" />);

    expect(await screen.findByText(title)).toBeTruthy();
    expect(screen.queryByRole("switch")).toBeNull();
  });
});
