import { cleanup, render, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Cowork } from "./Cowork";
import { NodeType } from "../core/coworkCore";
import { coworkNode, fakeCowork } from "../testing/stubCowork";

// The tree is given the same pages as the choice of a page to link,
// which jsdom cannot open from the editor.
const offered: string[][] = [];
vi.mock("@garam/design/cowork/tree/page-tree", () => ({
  PageTree: ({ pages }: { pages: Record<string, unknown> }) => {
    offered.push(Object.keys(pages).sort());
    return null;
  },
}));

afterEach(cleanup);

test("leaves out of the pages to choose a task and what is under it", async () => {
  const space = fakeCowork([
    coworkNode("Readme"),
    coworkNode("Plan", NodeType.NodePage, {
      properties: { assignee: "grn:user:sam" },
    }),
    coworkNode("Plan/Notes"),
    coworkNode("Plan/Notes/Deeper"),
  ]);
  render(
    <Cowork
      openLink={vi.fn()}
      account="grn:user:sam"
      core={{ coworkSpace: () => space }}
      space=""
      title="You"
    />,
  );

  await waitFor(() => expect(offered.at(-1)).toEqual(["n-Readme"]));
});
