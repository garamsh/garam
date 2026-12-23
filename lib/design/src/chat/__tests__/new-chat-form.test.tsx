import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { Dialog, DialogContent } from "../../ui/dialog";
import { NewChatForm } from "../new-chat-form";

const words = {
  title: "New chat",
  to: "To",
  search: "Name a bot",
  unpick: (name: string) => `Unpick ${name}`,
  noMatch: "No match",
  list: "Bots",
  cancel: "Cancel",
  start: "Start",
};

function show(
  bots: React.ComponentProps<typeof NewChatForm>["bots"] = [
    { id: "a", name: "Ada", detail: "Lab" },
    { id: "b", name: "Bo" },
  ],
  nobody?: string,
) {
  const start = vi.fn();
  render(
    <Dialog open>
      <DialogContent aria-describedby={undefined}>
        <NewChatForm
          bots={bots}
          words={words}
          nobody={nobody}
          mark={() => null}
          start={start}
          cancel={() => {}}
        />
      </DialogContent>
    </Dialog>,
  );
  return start;
}

const startButton = () => screen.getByRole("button", { name: "Start" });

describe("a new chat's form", () => {
  it("starts the chat with the bot chosen", async () => {
    const start = show();
    expect(startButton()).toBeDisabled();
    await userEvent.click(screen.getByRole("radio", { name: /Bo/ }));
    await userEvent.click(startButton());
    expect(start).toHaveBeenCalledWith("b");
  });

  it("finds a bot by where it runs, and starts nothing hidden", async () => {
    const start = show();
    await userEvent.click(screen.getByRole("radio", { name: /Bo/ }));
    const search = screen.getByRole("textbox", { name: "To" });
    await userEvent.type(search, "lab{Enter}");
    expect(screen.getAllByRole("radio")).toHaveLength(1);
    expect(startButton()).toBeDisabled();
    expect(start).not.toHaveBeenCalled();
  });

  it("finds a bot with a role by where it runs too", async () => {
    show([
      { id: "a", name: "Ada", detail: "Reviewer", find: "Reviewer Lab" },
      { id: "b", name: "Bo" },
    ]);
    const search = screen.getByRole("textbox", { name: "To" });
    for (const typed of ["ada", "review", "lab"]) {
      await userEvent.clear(search);
      await userEvent.type(search, typed);
      expect(screen.getAllByRole("radio")).toHaveLength(1);
    }
  });

  it("says there is no bot only where the app has words for it", () => {
    show([], "No bot yet");
    expect(screen.getByText("No bot yet")).toBeInTheDocument();
    expect(screen.queryByRole("textbox")).toBeNull();
  });

  it("keeps the search where the app has no such words", () => {
    show([]);
    expect(screen.getByRole("textbox")).toBeInTheDocument();
    expect(screen.getByText("No match")).toBeInTheDocument();
  });
});
