import { act, fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { MARKDOWN_KEY, VIEW_KEYS, VIEWS } from "../keys";
import { type SlashExtra, SlashMenu, type SlashWord } from "../slash-menu";

const t = (word: SlashWord) => word.split(".").pop()!;
const rect = new DOMRect(40, 100, 0, 20);

function menu(over: Partial<Parameters<typeof SlashMenu>[0]> = {}) {
  const choose = vi.fn();
  const close = vi.fn();
  render(
    <SlashMenu
      query=""
      rect={rect}
      chosen={0}
      bot="loa"
      t={t}
      choose={choose}
      close={close}
      {...over}
    />,
  );
  return { choose, close };
}

const options = () => screen.getAllByRole("option").map((o) => o.textContent);

describe("the slash menu", () => {
  it("lists the bot first, then blocks, views and links", () => {
    menu();
    const all = options();
    expect(all[0]).toContain("bot");
    expect(all).toHaveLength(20);
    expect(screen.getByRole("listbox", { name: "commands" })).toBeVisible();
  });

  it("does not offer a kind of line the app leaves out", () => {
    menu({ omit: ["canvas"] });
    expect(options()).toHaveLength(19);
    expect(options().join()).not.toContain("canvas");
  });

  it("offers a file only where the page keeps files", () => {
    menu({ files: true });
    expect(options()).toHaveLength(21);
    expect(options().join()).toContain("file");
  });

  it("has no bot line where no bot is named", () => {
    menu({ bot: undefined });
    expect(options().some((o) => o?.startsWith("bot"))).toBe(false);
  });

  it("narrows as the person types, by label and by other words", () => {
    menu({ query: "kanban" });
    expect(options()).toHaveLength(1);
    expect(options()[0]).toContain("board");
  });

  it("says so when nothing is found", () => {
    menu({ query: "zzz" });
    expect(screen.getByText("nothingFound")).toBeInTheDocument();
  });

  it("chooses the line under the pointer and passes its choice", () => {
    const { choose } = menu();
    fireEvent.click(screen.getByRole("option", { name: /h2/ }));
    expect(choose).toHaveBeenCalledWith({ kind: "block", type: "h2" });
  });

  it("passes the bot it was given when the bot line is chosen", () => {
    const { choose } = menu();
    fireEvent.click(screen.getAllByRole("option")[0]);
    expect(choose).toHaveBeenCalledWith({ kind: "bot", bot: "loa" });
  });

  it("marks the chosen line and wraps round at either end", () => {
    menu({ query: "h", chosen: -1 });
    const all = screen.getAllByRole("option");
    expect(all[all.length - 1]).toHaveAttribute("aria-selected", "true");
  });

  it("chooses the marked line when Enter is pressed elsewhere", () => {
    const { choose } = menu({ query: "quote", chosen: 0 });
    act(() => {
      document.dispatchEvent(new Event("slash-choose"));
    });
    expect(choose).toHaveBeenCalledWith({ kind: "block", type: "quote" });
  });

  it("closes where Enter finds nothing", () => {
    const { close, choose } = menu({ query: "zzz" });
    act(() => {
      document.dispatchEvent(new Event("slash-choose"));
    });
    expect(close).toHaveBeenCalledTimes(1);
    expect(choose).not.toHaveBeenCalled();
  });

  it("closes once the query is long, or has no match and a space", () => {
    const long = menu({ query: "x".repeat(25) });
    expect(long.close).toHaveBeenCalled();
    const spaced = menu({ query: "zzz " });
    expect(spaced.close).toHaveBeenCalled();
  });

  it("shows the key that makes each thing without the menu", () => {
    menu();
    const h1 = screen.getByRole("option", { name: /h1/ });
    expect(h1).toHaveTextContent(MARKDOWN_KEY.h1!);
    const table = screen.getByRole("option", { name: /table/ });
    expect(table).toHaveTextContent(VIEW_KEYS[VIEWS.indexOf("table")]);
  });

  it("offers the app's own lines in their groups and passes the one chosen", () => {
    const run = vi.fn();
    const { choose } = menu({
      extras: [
        {
          id: "room",
          label: "New chat room",
          also: "chat 채팅",
          icon: () => null,
          group: "slash.links",
          run,
        } as unknown as SlashExtra,
      ],
      query: "채팅",
    });
    expect(options()).toHaveLength(1);
    fireEvent.click(screen.getByRole("option", { name: /New chat room/ }));
    expect(choose).toHaveBeenCalledWith({ kind: "extra", id: "room", run });
  });
});
