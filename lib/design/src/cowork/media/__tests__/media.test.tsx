import { fireEvent, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { mount } from "../../../testing/cowork";
import { Canvas, FileLine, fileBlock } from "../media";

describe("a file dropped on a page", () => {
  it("keeps a small picture with its line", async () => {
    const file = new File(["png"], "logo.png", { type: "image/png" });
    const made = await fileBlock(file, "me");
    expect(made).toMatchObject({
      type: "file",
      by: "me",
      file: { name: "logo.png", size: 3, type: "image/png" },
    });
    expect(made.file?.data).toMatch(/^data:image\/png;base64,/);
  });

  it("keeps only the name and size of a file that is not a picture, or a picture too large", async () => {
    const text = await fileBlock(
      new File(["x"], "a.txt", { type: "text/plain" }),
      "me",
    );
    expect(text.file?.data).toBeUndefined();
    const big = new File([new Uint8Array(401 * 1024)], "big.png", {
      type: "image/png",
    });
    expect((await fileBlock(big, "me")).file?.data).toBeUndefined();
  });

  it("shows a picture with its caption, and any other file as its name and size", () => {
    const { unmount } = mount(
      <FileLine
        file={{ name: "logo.png", size: 3, type: "image/png", data: "data:x" }}
      />,
    );
    expect(screen.getByRole("img", { name: "logo.png" })).toHaveAttribute(
      "src",
      "data:x",
    );
    expect(screen.getByText(/logo.png · 3 B/)).toBeVisible();
    unmount();
    mount(
      <FileLine
        file={{
          name: "big.zip",
          size: 3 * 1024 * 1024,
          type: "application/zip",
        }}
      />,
    );
    expect(screen.getByText("big.zip")).toBeVisible();
    expect(screen.getByText("3.0 MB")).toBeVisible();
  });
});

describe("the canvas", () => {
  const draw = (svg: Element) => {
    svg.getBoundingClientRect = () =>
      ({ left: 0, top: 0, width: 640, height: 240 }) as DOMRect;
    fireEvent.pointerDown(svg, { button: 0, clientX: 10, clientY: 20 });
    fireEvent.pointerMove(svg, { clientX: 30, clientY: 40 });
    fireEvent.pointerUp(svg);
  };

  it("keeps a stroke as one path in the canvas's own units when the pointer is lifted", () => {
    const set = vi.fn();
    mount(<Canvas strokes={[]} readOnly={false} set={set} />);
    draw(screen.getByRole("img", { name: "block.canvas" }));
    expect(set).toHaveBeenCalledWith(["M10.0 20.0 L30.0 40.0"]);
  });

  it("keeps a touch with no movement as a dot", () => {
    const set = vi.fn();
    mount(<Canvas strokes={["M0 0 L1 1"]} readOnly={false} set={set} />);
    const svg = screen.getByRole("img", { name: "block.canvas" });
    svg.getBoundingClientRect = () =>
      ({ left: 0, top: 0, width: 640, height: 240 }) as DOMRect;
    fireEvent.pointerDown(svg, { button: 0, clientX: 5, clientY: 5 });
    fireEvent.pointerUp(svg);
    expect(set).toHaveBeenCalledWith(["M0 0 L1 1", "M5.0 5.0 l0.1 0"]);
  });

  it("takes the last stroke back, and only where there is one", async () => {
    const set = vi.fn();
    const { unmount } = mount(
      <Canvas
        strokes={["M0 0 L1 1", "M2 2 L3 3"]}
        readOnly={false}
        set={set}
      />,
    );
    await userEvent.click(screen.getByRole("button", { name: "canvas.undo" }));
    expect(set).toHaveBeenCalledWith(["M0 0 L1 1"]);
    unmount();
    mount(<Canvas strokes={[]} readOnly={false} set={set} />);
    expect(screen.queryByRole("button", { name: "canvas.undo" })).toBeNull();
    expect(screen.getByText("canvas.hint")).toBeVisible();
  });

  it("draws nothing where it is read-only", () => {
    const set = vi.fn();
    mount(<Canvas strokes={[]} readOnly set={set} />);
    draw(screen.getByRole("img", { name: "block.canvas" }));
    expect(set).not.toHaveBeenCalled();
    expect(screen.getByText("canvas.empty")).toBeVisible();
  });
});
