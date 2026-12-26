import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Markdown } from "./Markdown";

afterEach(cleanup);

test("renders headings, lists, links, code and tables", () => {
  const { container } = render(
    <Markdown
      text={[
        "# Title",
        "",
        "- one",
        "- two",
        "",
        "1. first",
        "",
        "[site](https://garam.sh)",
        "",
        "`inline`",
        "",
        "| a | b |",
        "| - | - |",
        "| 1 | 2 |",
        "",
        "```",
        "let x = 1;",
        "```",
      ].join("\n")}
    />,
  );
  expect(screen.getByRole("heading", { name: "Title" })).toBeDefined();
  expect(screen.getAllByRole("listitem")).toHaveLength(3);
  const link = screen.getByRole("link", { name: "site" });
  expect(link.getAttribute("href")).toBe("https://garam.sh");
  expect(link.getAttribute("rel")).toBe("noopener noreferrer");
  expect(screen.getByRole("table")).toBeDefined();
  expect(screen.getByText("inline").tagName).toBe("CODE");
  expect(container.querySelector("pre")?.textContent).toBe("let x = 1;");
});

test("shows HTML and scripts as text and never as markup", () => {
  const { container } = render(
    <Markdown
      text={
        '<script>alert(1)</script>\n\n<img src=x onerror="alert(1)">\n\nhi <b>there</b>'
      }
    />,
  );
  expect(container.querySelector("script")).toBeNull();
  expect(container.querySelector("img")).toBeNull();
  expect(container.querySelector("b")).toBeNull();
  expect(container.textContent).toContain("<script>alert(1)</script>");
  expect(container.textContent).toContain("<b>there</b>");
});

test("does not link a script scheme", () => {
  render(<Markdown text="[bad](javascript:alert(1))" />);
  expect(screen.queryByRole("link")).toBeNull();
  expect(screen.getByText("bad")).toBeDefined();
});

test("a code block scrolls sideways and copies", async () => {
  const writeText = vi.fn(async () => {});
  Object.assign(navigator, { clipboard: { writeText } });
  const { container } = render(<Markdown text={"```\nlong line\n```"} />);
  expect(container.querySelector("pre")?.className).toContain(
    "overflow-x-auto",
  );
  fireEvent.click(screen.getByRole("button", { name: "Copy code" }));
  expect(writeText).toHaveBeenCalledWith("long line");
});

test("a refused copy leaves the button as it was and raises nothing", async () => {
  const writeText = vi.fn(async () => {
    throw new Error("denied");
  });
  Object.assign(navigator, { clipboard: { writeText } });
  render(<Markdown text={"```\nx\n```"} />);
  fireEvent.click(screen.getByRole("button", { name: "Copy code" }));
  await Promise.resolve();
  expect(writeText).toHaveBeenCalledWith("x");
  expect(screen.getByRole("button", { name: "Copy code" })).toBeDefined();
});

test("a copy that throws at once leaves the button as it was and raises nothing", async () => {
  const writeText = vi.fn(() => {
    throw new Error("no clipboard");
  });
  Object.assign(navigator, { clipboard: { writeText } });
  render(<Markdown text={"```\nx\n```"} />);
  fireEvent.click(screen.getByRole("button", { name: "Copy code" }));
  await Promise.resolve();
  expect(writeText).toHaveBeenCalledWith("x");
  expect(screen.getByRole("button", { name: "Copy code" })).toBeDefined();
});

test("a page's headings stand apart by size and a message's stay its text's", () => {
  render(<Markdown text={"# On a page\n\n## Below it"} page />);
  render(<Markdown text={"# In a message"} />);
  const page = screen.getByRole("heading", { name: "On a page" });
  const below = screen.getByRole("heading", { name: "Below it" });
  const message = screen.getByRole("heading", { name: "In a message" });
  expect(page.className).toContain("text-[1.4375rem]");
  expect(below.className).toContain("text-lg");
  expect(message.className).toContain("text-base");
});

test("a task's box stands in its bullet's place", () => {
  render(<Markdown text={"- [ ] Open\n- [x] Shut"} />);
  const [open, shut] = screen.getAllByRole("listitem");
  expect(open.className).toContain("list-none");
  expect(within(open).getByRole("checkbox")).toBeDefined();
  expect((within(shut).getByRole("checkbox") as HTMLInputElement).checked).toBe(
    true,
  );
});
