import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import type { SharedPage } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import { SharedKind } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import { NodeType } from "../core/coworkCore";
import type { SharedWithMeCalls } from "../core/sharedWithMe";
import { coworkNode, fakeCowork } from "../testing/stubCowork";
import { Cowork } from "./Cowork";

beforeEach(() => {
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  );
  Element.prototype.scrollIntoView = vi.fn();
  Range.prototype.getClientRects = () =>
    [] as unknown as ReturnType<Range["getClientRects"]>;
  Range.prototype.getBoundingClientRect = () => new DOMRect(0, 0, 0, 0);
});

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const changedAt = "2026-12-01T09:00:00Z";
const nodeShare = (node: string, name: string, org = "acme"): SharedPage => ({
  share: `s-${node}`,
  kind: SharedKind.SharedNode,
  org,
  node,
  name,
  ownerName: "Ann",
  changedAt,
});
const copy: SharedPage = {
  share: "s-copy",
  kind: SharedKind.SharedCopyOf,
  name: "Trip notes",
  ownerName: "Ben",
  changedAt,
};

const calls = (pages: SharedPage[]): SharedWithMeCalls => ({
  list: async () => pages,
  page: vi.fn(async () => ({ ...copy, body: "Pack the tent." })),
  exportPage: vi.fn(async () => ({
    name: "Trip notes.md",
    mediaType: "text/markdown",
    content: "Pack the tent.",
  })),
});

const show = (space: string, shared: SharedWithMeCalls) => {
  const cowork = fakeCowork([
    coworkNode("Handbook"),
    coworkNode("Plan"),
    coworkNode("Guide"),
    coworkNode("Guide/Setup"),
    // Its folder is not one the person reads.
    coworkNode("Sealed/Budget", NodeType.NodePage, { body: "Forty." }),
  ]);
  const core = { coworkSpace: () => cowork, sharedWithMe: shared };
  render(
    <Cowork
      openLink={vi.fn()}
      account="grn:user:sam"
      core={core}
      space={space}
      title="Acme"
    />,
  );
};

const group = () => screen.findByRole("region", { name: "Shared with you" });
const inTree = async (name: string) =>
  within(await screen.findByRole("tree")).queryByRole("treeitem", {
    name: new RegExp(`^${name}`),
  });

test("an organization's pages shared with the person are listed apart, and open as its pages", async () => {
  show(
    "acme",
    calls([
      nodeShare("n-Sealed/Budget", "Budget"),
      nodeShare("n-Plan", "Plan"),
      nodeShare("n-Elsewhere", "Elsewhere", "other"),
      copy,
    ]),
  );

  const apart = await group();
  expect(
    within(apart)
      .getAllByRole("button")
      .map((b) => b.textContent),
  ).toEqual(["Budget", "Plan"]);
  // Nothing but the group is drawn under the tree.
  expect(screen.queryByText(",", { exact: true })).toBeNull();
  await waitFor(async () => expect(await inTree("Handbook")).toBeTruthy());
  expect(await inTree("Plan")).toBeNull();

  fireEvent.click(within(apart).getByRole("button", { name: "Budget" }));

  expect(
    (await screen.findByRole("textbox", { name: "Title" })).textContent,
  ).toBe("Budget");
});

test("a shared page with pages under it stays in the tree, and is listed once", async () => {
  show("acme", calls([nodeShare("n-Guide", "Guide")]));

  await waitFor(async () => expect(await inTree("Guide")).toBeTruthy());

  expect(screen.queryByRole("region", { name: "Shared with you" })).toBeNull();
});

test("the person's own space lists the copies alone, which are read and exported", async () => {
  const shared = calls([copy, nodeShare("n-Plan", "Plan")]);
  show("", shared);

  const apart = await group();
  expect(
    within(apart)
      .getAllByRole("button")
      .map((b) => b.textContent),
  ).toEqual(["Trip notes"]);
  fireEvent.click(within(apart).getByRole("button", { name: "Trip notes" }));

  expect(
    await screen.findByRole("heading", { name: "Trip notes" }),
  ).toBeTruthy();
  expect(screen.getByText("Pack the tent.")).toBeTruthy();
  expect(screen.getByText(/^Ben /)).toBeTruthy();
  expect(shared.page).toHaveBeenCalledWith("s-copy");

  fireEvent.click(screen.getByRole("button", { name: "Export" }));
  fireEvent.click(await screen.findByRole("button", { name: /^Markdown/ }));

  await waitFor(() =>
    expect(shared.exportPage).toHaveBeenCalledWith("s-copy", "markdown"),
  );
});

test("a list that cannot be read is said under its name", async () => {
  show("", {
    ...calls([]),
    list: async () => {
      throw new Error("the platform is out of reach");
    },
  });

  expect(within(await group()).getByRole("alert").textContent).toContain(
    "could not be read",
  );
});
