import { fireEvent, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { mount } from "../../../testing/cowork";
import { fileOf, memoryFiles } from "../../../testing/files";
import { FileLine } from "../file-line";
import { parseCsv } from "../renderers/csv";
import { readStart } from "../renderers/start";

const answer = (text: string, status = 206) =>
  vi.fn(async () => new Response(text, { status }));

afterEach(() => vi.unstubAllGlobals());

const shown = (name: string, type: string, size: number) => {
  const { port } = memoryFiles();
  return mount(<FileLine file={fileOf({ name, type, size })} port={port} />);
};

describe("reading the start of a file", () => {
  it("asks for no more than it shows, and says where there is more", async () => {
    const fetch = answer("abcd");
    vi.stubGlobal("fetch", fetch);
    expect(await readStart("x", 10, 4)).toEqual({ text: "abcd", cut: true });
    expect(fetch).toHaveBeenCalledWith(
      "x",
      expect.objectContaining({ headers: { Range: "bytes=0-3" } }),
    );
  });

  it("stops at its bound where the whole file is answered", async () => {
    vi.stubGlobal("fetch", answer("abcdefghij", 200));
    expect((await readStart("x", 10, 4)).text).toBe("abcd");
  });

  it("asks nothing of an empty file", async () => {
    const fetch = answer("");
    vi.stubGlobal("fetch", fetch);
    expect(await readStart("x", 0, 4)).toEqual({ text: "", cut: false });
    expect(fetch).not.toHaveBeenCalled();
  });

  it("refuses an address that answers an error", async () => {
    vi.stubGlobal("fetch", answer("no", 503));
    await expect(readStart("x", 2, 4)).rejects.toThrow("503");
  });
});

describe("the text renderers", () => {
  it("shows a text as letters, never as markup", async () => {
    vi.stubGlobal("fetch", answer("<img src=x onerror=alert(1)>"));
    const { container } = shown("a.txt", "text/plain", 28);
    expect(await screen.findByText(/onerror/)).toBeVisible();
    expect(container.querySelector("img")).toBeNull();
    expect(screen.queryByText("file.startOnly")).toBeNull();
  });

  it("says that only the start is shown of a large one", async () => {
    vi.stubGlobal("fetch", answer("start"));
    shown("a.go", "text/plain", 2 << 20);
    expect(await screen.findByText("file.startOnly")).toBeVisible();
  });

  it("leaves a file that cannot be read to be downloaded", async () => {
    vi.stubGlobal("fetch", answer("no", 500));
    shown("a.txt", "text/plain", 5);
    await vi.waitFor(() =>
      expect(screen.queryByRole("button", { name: /file\.open/ })).toBeNull(),
    );
    expect(screen.queryByText("no")).toBeNull();
  });
});

describe("markdown", () => {
  it("draws its lines, and a link never moves the app", async () => {
    vi.stubGlobal(
      "fetch",
      answer("# Head\n- [out](https://a.test/)\n[in](#/p/secret)"),
    );
    const open = vi.fn();
    vi.stubGlobal("open", open);
    shown("a.md", "text/markdown", 60);
    const out = await screen.findByRole("link", { name: "out" });
    expect(fireEvent.click(out)).toBe(false);
    expect(open).toHaveBeenCalledWith("https://a.test/", "_blank", "noopener");
    expect(screen.queryByText("# Head")).toBeNull();
    open.mockClear();
    const inside = screen.getByText("in").closest("a");
    if (inside) expect(fireEvent.click(inside)).toBe(false);
    expect(open).not.toHaveBeenCalled();
  });
});

describe("a markdown note and columns", () => {
  it("draws the note without its marker and no mark of the columns", async () => {
    const body =
      "> [!note] key\n<!-- columns -->\nleft\n<!-- column -->\nright\n<!-- /columns -->";
    vi.stubGlobal("fetch", async () => new Response(body));
    shown("a.md", "text/markdown", body.length);
    await screen.findByText("right");
    expect(screen.getByRole("document").textContent).toBe("keyleftright");
    expect(screen.getByRole("document").children).toHaveLength(3);
  });
});

describe("a markdown to-do", () => {
  it("is drawn with the editor's box, which cannot be ticked", async () => {
    vi.stubGlobal("fetch", answer("- [x] done\n- [ ] left"));
    shown("a.md", "text/markdown", 22);
    const done = await screen.findByRole("checkbox", { name: "done" });
    expect(done).toBeChecked();
    expect(screen.getByRole("checkbox", { name: "left" })).not.toBeChecked();
    fireEvent.click(done);
    expect(done).toBeChecked();
  });
});

describe("csv", () => {
  it("reads quoted fields, with their commas, quotes and breaks", () => {
    expect(parseCsv('a,b\r\n"c,d","e ""f""\ng"\nh,\n')).toEqual([
      ["a", "b"],
      ["c,d", 'e "f"\ng'],
      ["h", ""],
    ]);
  });

  it("draws the rows in sight alone", async () => {
    const rows = Array.from({ length: 5000 }, (_, i) => `row${i},${i}`);
    const text = `name,n\n${rows.join("\n")}`;
    vi.stubGlobal("fetch", answer(text));
    shown("a.csv", "text/csv", text.length);
    const table = await screen.findByRole("table");
    expect(table).toHaveAttribute("aria-rowcount", "5001");
    expect(within(table).getByText("row0")).toBeVisible();
    expect(within(table).queryByText("row4999")).toBeNull();
    expect(within(table).getAllByRole("row").length).toBeLessThan(100);
    const region = screen.getByRole("region", { name: "a.csv" });
    Object.defineProperty(region, "scrollTop", { value: 4999 * 33 });
    fireEvent.scroll(region);
    expect(within(table).getByText("row4999")).toBeVisible();
    expect(within(table).queryByText("row0")).toBeNull();
  });
});
