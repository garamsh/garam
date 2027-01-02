import { render, screen } from "@testing-library/react";
import { expect, test, vi } from "vitest";

import { KeptNotices } from "./KeptNotices";
import { useKeptSince } from "./useKeptSince";

test("says what a finished deletion left of the open bot's chats", async () => {
  const takeKept = vi.fn(async () => ({
    keptBy: "codex",
    missing: "",
    retries: false,
    botRemoved: false,
  }));
  const core = { takeKept };
  const Open = () => {
    useKeptSince(core, { id: "ada", name: "Ada" });
    return null;
  };
  render(
    <KeptNotices>
      <Open />
    </KeptNotices>,
  );

  expect((await screen.findByRole("alertdialog")).textContent).toContain(
    "codex",
  );
  expect(takeKept).toHaveBeenCalledWith("ada");
});
