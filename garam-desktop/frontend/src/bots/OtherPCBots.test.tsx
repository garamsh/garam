import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, test, vi } from "vitest";

import type { OtherPCBot } from "../core/registeredBots";
import { OtherPCBots } from "./OtherPCBots";

const old: OtherPCBot = {
  grn: "grn:root/iam/bot/b1",
  name: "mira",
  pc: "old laptop",
  on: true,
  registered: "2026-12-01T00:00:00Z",
};

const ask = async () =>
  userEvent.click(
    await screen.findByRole("button", { name: "Delete mira on another PC" }),
  );

const said = () => screen.getByRole("alertdialog").textContent;

describe("the bots of other PCs", () => {
  test("says what goes and what stays before it deletes", async () => {
    const remove = vi.fn(async () => true);
    const list = vi.fn(async () => [old]);
    render(
      <OtherPCBots core={{ otherPCBots: list, deleteOtherPCBot: remove }} />,
    );

    await ask();

    expect(said()).toContain("old laptop");
    expect(said()).toContain("That PC is on now.");
    expect(said()).toContain("stay on that PC");
    expect(remove).not.toHaveBeenCalled();
    list.mockResolvedValue([]);
    await userEvent.click(screen.getByRole("button", { name: "Delete" }));
    expect(remove).toHaveBeenCalledWith(old.grn);
    expect(screen.queryByText("mira")).toBeNull();
  });

  test("says it is unknown where garam did not answer, and reads again", async () => {
    const list = vi.fn(async () => [old]);
    render(
      <OtherPCBots
        core={{ otherPCBots: list, deleteOtherPCBot: async () => false }}
      />,
    );
    await ask();

    await userEvent.click(screen.getByRole("button", { name: "Delete" }));

    expect((await screen.findByRole("alert")).textContent).toContain(
      "It isn’t known whether the bot was deleted.",
    );
    expect(list).toHaveBeenCalledTimes(2);
  });
});
