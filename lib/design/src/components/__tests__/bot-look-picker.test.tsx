import { fireEvent, render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { BOT_CHARACTERS, type BotLook } from "../../lib/bot-look";
import { BotLookPicker, type BotLookPickerWords } from "../bot-look-picker";

const look: BotLook = {
  color: "teal",
  head: "cap",
  face: null,
  tool: "wrench",
};

const words: BotLookPickerWords = {
  preview: "Preview",
  character: "Character",
  color: "Color",
  headwear: "Headwear",
  face: "Face",
  tool: "Tool",
  noHeadwear: "No headwear",
  noFace: "Nothing on the face",
  noTool: "No tool",
  characters: {
    Loa: "Loa",
    Reviewer: "Reviewer",
    Researcher: "Researcher",
    Ops: "Ops",
    Writer: "Writer",
    Guide: "Guide",
  },
  colors: {
    indigo: "Indigo",
    amber: "Amber",
    teal: "Teal",
    orange: "Orange",
    rose: "Rose",
    lime: "Lime",
  },
  heads: {
    headset: "Headset",
    hardhat: "Hard hat",
    cap: "Cap",
    beanie: "Beanie",
    antenna: "Antenna",
  },
  faces: { glasses: "Glasses" },
  tools: {
    clipboard: "Clipboard",
    magnifier: "Magnifier",
    wrench: "Wrench",
    pencil: "Pencil",
  },
};

function option(group: string, name: string): HTMLInputElement {
  return within(screen.getByRole("group", { name: group })).getByRole("radio", {
    name,
  });
}

describe("BotLookPicker", () => {
  it("marks what the bot wears now", () => {
    render(<BotLookPicker words={words} value={look} onChange={() => {}} />);
    expect(option("Color", "Teal").checked).toBe(true);
    expect(option("Headwear", "Cap").checked).toBe(true);
    expect(option("Face", "Nothing on the face").checked).toBe(true);
    expect(option("Tool", "Wrench").checked).toBe(true);
    expect(option("Color", "Rose").checked).toBe(false);
  });

  it.each([
    ["Color", "Rose", { color: "rose" }],
    ["Headwear", "Hard hat", { head: "hardhat" }],
    ["Headwear", "No headwear", { head: null }],
    ["Face", "Glasses", { face: "glasses" }],
    ["Tool", "No tool", { tool: null }],
  ])("changes only the %s on picking %s", (group, name, change) => {
    const onChange = vi.fn();
    render(<BotLookPicker words={words} value={look} onChange={onChange} />);
    fireEvent.click(option(group, name));
    expect(onChange).toHaveBeenCalledWith({ ...look, ...change });
  });

  it("takes a whole ready-made character at once", () => {
    const onChange = vi.fn();
    render(<BotLookPicker words={words} value={look} onChange={onChange} />);
    fireEvent.click(option("Character", "Writer"));
    expect(onChange).toHaveBeenCalledWith(
      BOT_CHARACTERS.find((c) => c.name === "Writer")?.look,
    );
  });

  it("keeps two pickers on one page apart", () => {
    render(
      <>
        <BotLookPicker words={words} value={look} onChange={() => {}} />
        <BotLookPicker
          words={words}
          value={{ ...look, color: "rose" }}
          onChange={() => {}}
        />
      </>,
    );
    const [first, second] = screen.getAllByRole("radio", { name: "Teal" });
    expect((first as HTMLInputElement).checked).toBe(true);
    expect((second as HTMLInputElement).name).not.toBe(
      (first as HTMLInputElement).name,
    );
  });
});
