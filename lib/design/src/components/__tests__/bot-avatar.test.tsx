import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { defaultBotLook, type BotLook } from "../../lib/bot-look";
import { BotAvatar } from "../bot-avatar";

const dressed: BotLook = {
  color: "teal",
  head: "cap",
  face: "glasses",
  tool: "wrench",
};

function layers(container: HTMLElement): string[] {
  return Array.from(
    container.querySelectorAll("img"),
    (img) => img.getAttribute("data-layer") ?? "",
  );
}

function crop(container: HTMLElement): string | null | undefined {
  return container
    .querySelector("[data-slot=bot-avatar]")
    ?.getAttribute("data-crop");
}

describe("BotAvatar", () => {
  it("stacks the body, face, headwear and tool, in that order", () => {
    const { container } = render(<BotAvatar look={dressed} size={96} />);
    expect(layers(container)).toEqual([
      "body-teal",
      "face-glasses",
      "head-cap",
      "tool-wrench",
    ]);
    const sources = Array.from(container.querySelectorAll("img"), (img) =>
      img.getAttribute("src"),
    );
    expect(sources).toEqual([
      expect.stringContaining("body-teal"),
      expect.stringContaining("face-glasses"),
      expect.stringContaining("head-cap"),
      expect.stringContaining("hand-wrench"),
    ]);
  });

  it("draws nothing for an empty slot", () => {
    const { container } = render(
      <BotAvatar
        look={{ color: "rose", head: null, face: null, tool: null }}
        size={96}
      />,
    );
    expect(layers(container)).toEqual(["body-rose"]);
  });

  it.each([24, 28])("shows the head alone at %ipx", (size) => {
    const { container } = render(<BotAvatar look={dressed} size={size} />);
    expect(crop(container)).toBe("head");
    const stack = container.querySelector("img")?.parentElement;
    // The 720px head square of the 1024px canvas fills the avatar.
    expect(parseFloat(stack?.style.width ?? "")).toBeCloseTo(142.22, 1);
    expect(parseFloat(stack?.style.left ?? "")).toBeCloseTo(-21.11, 1);
    expect(parseFloat(stack?.style.top ?? "")).toBeCloseTo(-5.56, 1);
  });

  it.each([29, 96])("shows the head alone at %ipx when asked to", (size) => {
    const { container } = render(
      <BotAvatar look={dressed} size={size} headOnly />,
    );
    expect(crop(container)).toBe("head");
    const stack = container.querySelector("img")?.parentElement;
    expect(parseFloat(stack?.style.width ?? "")).toBeCloseTo(142.22, 1);
  });

  it.each([29, 40, 96])("shows the whole bot at %ipx", (size) => {
    const { container } = render(<BotAvatar look={dressed} size={size} />);
    expect(crop(container)).toBe("none");
    const stack = container.querySelector("img")?.parentElement;
    expect(stack?.style.width).toBe("100%");
  });

  it.each([undefined, null])(
    "draws a bot whose saved look is %s by its id",
    (look) => {
      const saved = render(<BotAvatar botId="bot-2" look={look} size={96} />);
      const byId = render(
        <BotAvatar look={defaultBotLook("bot-2")} size={96} />,
      );
      expect(layers(saved.container)).toEqual(layers(byId.container));
    },
  );

  it("draws the saved look over the id's", () => {
    const { container } = render(
      <BotAvatar botId="bot-2" look={dressed} size={96} />,
    );
    expect(layers(container)[0]).toBe("body-teal");
  });

  it("is named only when a label is given", () => {
    const { container, rerender, queryByRole } = render(
      <BotAvatar botId="bot-1" size={40} />,
    );
    expect(queryByRole("img")).toBeNull();
    expect(container.firstElementChild?.getAttribute("aria-hidden")).toBe(
      "true",
    );
    rerender(<BotAvatar botId="bot-1" size={40} label="Reviewer" />);
    expect(queryByRole("img", { name: "Reviewer" })).not.toBeNull();
  });

  // A look saved by another version of the kit (#2472).
  it("draws the bot's default part where the look names an unknown one", () => {
    const saved = {
      color: "plaid",
      head: "crown",
      face: "monocle",
      tool: "wrench",
    } as unknown as BotLook;
    const { container } = render(
      <BotAvatar botId="bot-2" look={saved} size={96} />,
    );
    // bot-2's default is Ops: orange, a hard hat, nothing on the face.
    expect(layers(container)).toEqual([
      "body-orange",
      "head-hardhat",
      "tool-wrench",
    ]);
  });
});
