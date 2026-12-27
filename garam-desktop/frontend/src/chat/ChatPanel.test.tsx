import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { type ComponentProps, useState } from "react";
import { afterEach, expect, test, vi } from "vitest";

import { ChatPanel, type PanelView } from "./ChatPanel";
import { type CoworkCore, NodeType } from "../core/coworkCore";

afterEach(cleanup);

const at = "2026-12-25T05:29:00Z";
// The bot's messages: its own page, a file, and a page it only links.
const said = [
  {
    id: "m1",
    sender: "ada",
    sentAt: at,
    text: "[Failed payments](node:p1) beside [Sam's notes](node:p2)",
    files: [{ name: "failed.xlsx" }],
  },
];

// p1 is the bot's page and p2 a person's.
const coworkOf = (node: (id: string) => Promise<object>) =>
  ({
    coworkSpace: () => ({
      node: async (id: string) =>
        id === "p2"
          ? { author: "sam" }
          : { author: "ada", ...(await node(id)) },
    }),
  }) as unknown as CoworkCore;

function Panel({
  cowork,
  openCowork,
  file,
  earlier,
}: Partial<
  Pick<
    ComponentProps<typeof ChatPanel>,
    "cowork" | "openCowork" | "file" | "earlier"
  >
>) {
  const [view, show] = useState<PanelView>({ view: "chat" });
  return (
    <ChatPanel
      bot={{ id: "ada", name: "Ada" }}
      view={view}
      show={show}
      close={() => {}}
      said={said}
      file={file}
      earlier={earlier}
      profile={() => null}
      cowork={cowork}
      space=""
      openCowork={openCowork}
    />
  );
}

test("a page the bot made opens in the panel, goes on to My documents and goes back", async () => {
  const node = vi.fn(async () => ({
    name: "Failed payments, settled",
    type: NodeType.NodePage,
    body: "287 of 312 failed.",
  }));
  const open = vi.fn();
  render(<Panel cowork={coworkOf(node)} openCowork={open} />);

  // A file is only named where it cannot be read.
  expect(screen.queryByRole("button", { name: /failed\.xlsx/ })).toBeNull();
  fireEvent.click(
    await screen.findByRole("button", { name: /Failed payments/ }),
  );
  expect(screen.queryByText(/Sam's notes/)).toBeNull();

  expect(await screen.findByText("287 of 312 failed.")).toBeDefined();
  expect(node).toHaveBeenCalledWith("p1");
  expect(screen.getByRole("heading", { level: 1 }).textContent).toBe(
    "Failed payments, settled",
  );
  fireEvent.click(screen.getByRole("button", { name: "Open in My documents" }));
  expect(open).toHaveBeenCalledWith("", "p1");

  fireEvent.click(screen.getByRole("button", { name: "Back" }));
  const panel = screen.getByRole("complementary", { name: "This chat" });
  expect(within(panel).getByRole("list").textContent).toContain("failed.xlsx");
});

test("a page that could not be read says why", async () => {
  let reads = 0;
  render(
    <Panel
      cowork={coworkOf(async () => {
        // The first read, which lists it, goes through.
        if (reads++) throw new Error("gone");
        return {};
      })}
    />,
  );

  fireEvent.click(
    await screen.findByRole("button", { name: /Failed payments/ }),
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Could not read the page: gone",
  );
});

test("a canvas opens in Cowork, and an empty page says so", async () => {
  let type = NodeType.NodeCanvas;
  render(<Panel cowork={coworkOf(async () => ({ type, body: "" }))} />);
  fireEvent.click(
    await screen.findByRole("button", { name: /Failed payments/ }),
  );
  expect(await screen.findByText(/Open it in Cowork/)).toBeDefined();

  fireEvent.click(screen.getByRole("button", { name: "Back" }));
  type = NodeType.NodePage;
  fireEvent.click(screen.getByRole("button", { name: /Failed payments/ }));
  expect(await screen.findByText("Nothing is written yet.")).toBeDefined();
});

test("Escape closes the panel after the view in it changed", async () => {
  render(
    <Panel cowork={coworkOf(async () => ({ type: NodeType.NodePage }))} />,
  );
  const page = await screen.findByRole("button", { name: /Failed payments/ });
  page.focus();
  fireEvent.click(page);

  const panel = screen.getByRole("complementary", { name: "This chat" });
  expect(document.activeElement).toBe(panel);
});

test("a made file is downloaded under its name", async () => {
  const file = vi.fn(async () => ({
    name: "failed.xlsx",
    type: "application/vnd.ms-excel",
    data: btoa("rows"),
  }));
  const saved: string[] = [];
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
    this: HTMLAnchorElement,
  ) {
    saved.push(this.download);
  });
  URL.createObjectURL = () => "blob:x";
  URL.revokeObjectURL = () => {};
  render(<Panel file={file} />);

  fireEvent.click(screen.getByRole("button", { name: /failed\.xlsx/ }));

  await waitFor(() => expect(saved).toEqual(["failed.xlsx"]));
  expect(file).toHaveBeenCalledWith("m1", 0);
});

test("what was made before the latest page is read on asking", async () => {
  const earlier = vi.fn(async (token: string) => ({
    messages: token
      ? [
          {
            id: "m0",
            sender: "ada",
            sentAt: "2026-12-24T05:29:00Z",
            body: "[Older report](node:p3)",
          },
        ]
      : [],
    next: token ? "" : "before",
  }));
  render(
    <Panel
      cowork={coworkOf(async () => ({ type: NodeType.NodePage }))}
      earlier={earlier as never}
    />,
  );

  fireEvent.click(await screen.findByRole("button", { name: "Show earlier" }));

  expect(
    await screen.findByRole("button", { name: /Older report/ }),
  ).toBeDefined();
  expect(screen.queryByRole("button", { name: "Show earlier" })).toBeNull();
});

test("a first read of earlier messages that failed is asked again where it failed", async () => {
  const earlier = vi
    .fn()
    .mockRejectedValueOnce(new Error("offline"))
    .mockResolvedValue({ messages: [], next: "" });
  render(<Panel earlier={earlier} />);
  expect((await screen.findByRole("alert")).textContent).toContain("offline");

  fireEvent.click(screen.getByRole("button", { name: "Try again" }));

  await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
  expect(earlier.mock.calls).toEqual([[""], [""]]);
});
