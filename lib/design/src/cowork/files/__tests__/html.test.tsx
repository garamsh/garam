import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";

import { expectTouchSized, mount } from "../../../testing/cowork";
import { fileOf, memoryFiles } from "../../../testing/files";
import { FileLine } from "../file-line";

afterEach(() => vi.unstubAllGlobals());

const file = (type = "text/html") => fileOf({ name: "r.html", type });
const frame = () => document.querySelector("iframe")!;

describe("HTML and SVG", () => {
  it.each(["text/html", "image/svg+xml"])(
    "shows %s in a frame that may run script and nothing else",
    async (type) => {
      const { port } = memoryFiles();
      port.viewAddress = async () => "https://view.test/one";
      const { container } = mount(<FileLine file={file(type)} port={port} />);
      await waitFor(() => expect(frame()).not.toBeNull());
      expect(frame().getAttribute("src")).toBe("https://view.test/one");
      expect(frame().getAttribute("sandbox")).toBe("allow-scripts");
      expect(frame().getAttribute("referrerpolicy")).toBe("no-referrer");
      expect(frame()).not.toHaveAttribute("allow");
      expect(frame()).not.toHaveAttribute("srcdoc");
      expect(screen.getByText("file.noOutside")).toBeVisible();
      expectTouchSized(container);
    },
  );

  it("asks for a new address to read it again", async () => {
    const { port } = memoryFiles();
    let asked = 0;
    port.viewAddress = async () => `https://view.test/${++asked}`;
    mount(<FileLine file={file()} port={port} />);
    await waitFor(() => expect(frame()).not.toBeNull());
    const first = frame();
    await userEvent.click(screen.getByRole("button", { name: "file.reload" }));
    await waitFor(() =>
      expect(frame().getAttribute("src")).toBe("https://view.test/2"),
    );
    expect(frame()).not.toBe(first);
  });

  it("shows the source, as letters, where the app has no address apart", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("<script>alert(1)</script>")),
    );
    const { port } = memoryFiles();
    mount(<FileLine file={file()} port={port} />);
    expect(await screen.findByText("<script>alert(1)</script>")).toBeVisible();
    expect(frame()).toBeNull();
    expect(document.querySelector("script")).toBeNull();
  });

  it("leaves one with no address to be downloaded", async () => {
    const { port } = memoryFiles();
    port.viewAddress = async () => {
      throw new Error("no");
    };
    mount(<FileLine file={file()} port={port} />);
    await waitFor(() =>
      expect(screen.queryByRole("button", { name: /file\.open/ })).toBeNull(),
    );
    expect(frame()).toBeNull();
  });

  it("is never written into the app's page", () => {
    const source = readFileSync(
      join(__dirname, "../renderers/html.tsx"),
      "utf8",
    );
    expect(source).not.toMatch(/srcdoc|dangerouslySetInnerHTML/i);
  });
});
