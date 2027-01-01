import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { BotBox, type BoxThread } from "../bot-box";
import { type ArrivalsEnv, ArrivalsProvider } from "../env";
import { sender } from "../testing";

const env: ArrivalsEnv = {
  t: (word, values) =>
    values ? `${word} ${Object.values(values).join(" ")}` : word,
  when: (at) => at.slice(11, 16),
  why: (error) => (error as Error).message,
  open: () => {},
  openLink: () => {},
};

const thread = (name: string, unread: boolean, at: string): BoxThread => ({
  id: name,
  with: sender(name, true),
  at,
  title: `${name} says`,
  unread,
  messages: [{ id: name, from: sender(name, true), at, text: `${name} body` }],
});

describe("BotBox", () => {
  it("shows unread ones apart and only reads", async () => {
    const threads = [
      thread("Kai", false, "2026-12-28T12:00:00Z"),
      thread("Bori", true, "2026-12-28T11:00:00Z"),
    ];
    render(
      <ArrivalsProvider env={env}>
        <BotBox port={{ read: async () => threads }} bot="Roa" />
      </ArrivalsProvider>,
    );
    const unread = await screen.findByRole("region", {
      name: "arrivals.box.unread",
    });
    expect(within(unread).getByText("Bori says")).toBeTruthy();
    expect(screen.getByText("Bori body")).toBeTruthy();

    await userEvent.setup().click(screen.getByText("Kai says"));
    expect(screen.getByText("Kai body")).toBeTruthy();
    expect(screen.getByText("arrivals.box.readOnly Roa")).toBeTruthy();
    expect(screen.queryByRole("textbox")).toBeNull();
  });
});
