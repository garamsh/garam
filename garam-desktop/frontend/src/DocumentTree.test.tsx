import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { DocumentTree } from "./DocumentTree";
import { DocumentFormat, type DocumentSummary } from "./hub";

afterEach(cleanup);

const doc = (id: string, title: string): DocumentSummary => ({
  id,
  title,
  description: "",
  format: DocumentFormat.FormatMarkdown,
  folder: "",
  author: "ada",
  editor: "ada",
  version: 1,
  createdAt: "2026-12-11T10:00:00Z",
  changedAt: "2026-12-11T10:00:00Z",
});

test("a document being edited shows a dot, and a folder the word for who it is shared with", () => {
  render(
    <DocumentTree
      folders={[
        {
          id: "f1",
          name: "Specs",
          parent: "",
          creator: "owner",
          createdAt: "",
          rules: [],
        },
      ]}
      documents={[doc("d1", "Plan"), doc("d2", "Notes")]}
      closed={new Set()}
      query=""
      select={vi.fn()}
      toggle={vi.fn()}
      scopes={new Map([["f1", "Ada"]])}
      editing={new Set(["d1"])}
    />,
  );

  expect(screen.getAllByRole("img", { name: "Editing now" })).toHaveLength(1);
  expect(
    screen.getByRole("button", { name: /^Plan/ }).querySelector('[role="img"]'),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: /^Specs/ }).textContent).toBe(
    "SpecsAda",
  );
});
