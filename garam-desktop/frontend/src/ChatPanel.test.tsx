import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { useState } from "react";
import { afterEach, expect, test, vi } from "vitest";

import { ChatPanel, type PanelView } from "./ChatPanel";
import { type CoworkCore, NodeType } from "./coworkCore";

afterEach(cleanup);

const made = [
  {
    kind: "page",
    id: "p1",
    name: "Failed payments",
    at: "2026-12-25T05:29:00Z",
  },
  { kind: "file", name: "failed.xlsx", at: "2026-12-25T05:29:00Z" },
] as const;

const coworkOf = (node: (id: string) => Promise<unknown>) =>
  ({ coworkSpace: () => ({ node }) }) as unknown as CoworkCore;

function Panel({
  cowork,
  openCowork,
}: {
  cowork?: CoworkCore;
  openCowork?: (space: string, page: string) => void;
}) {
  const [view, show] = useState<PanelView>({ view: "chat" });
  return (
    <ChatPanel
      bot={{ id: "ada", name: "Ada" }}
      view={view}
      show={show}
      close={() => {}}
      made={made}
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

  // A file is only named.
  expect(screen.queryByRole("button", { name: /failed\.xlsx/ })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: /Failed payments/ }));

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
  render(
    <Panel
      cowork={coworkOf(async () => {
        throw new Error("gone");
      })}
    />,
  );

  fireEvent.click(screen.getByRole("button", { name: /Failed payments/ }));

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Could not read the page: gone",
  );
});
