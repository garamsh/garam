import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { OrgDocuments } from "./OrgDocuments";
import {
  DocumentFormat,
  type DocumentSummary,
  type HubCore,
  Kind,
} from "./hub";
import { stubHub } from "./stubHub";
import { stubOrganization } from "./stubOrganization";

afterEach(cleanup);

const doc = (id: string, title: string, folder = ""): DocumentSummary => ({
  id,
  title,
  description: "",
  format: DocumentFormat.FormatMarkdown,
  folder,
  author: "ada",
  editor: "ada",
  version: 1,
  createdAt: "2026-12-11T10:00:00Z",
  changedAt: "2026-12-11T10:00:00Z",
});

const core = {
  ...stubHub,
  ...stubOrganization,
  participants: async () => [
    { id: "ada", kind: Kind.KindBot, name: "Ada", role: "", look: "" },
  ],
  documents: async () => [
    doc("d1", "Org plan"),
    doc("d2", "Other plan"),
    doc("d3", "Own notes"),
  ],
  documentOrganizations: async () => [
    { item: "d1", organization: "o1" },
    { item: "d2", organization: "o2" },
  ],
  documentsEditing: async () => [
    { document: "d1", editors: [{ participant: "ada", since: "" }] },
  ],
} as HubCore;

test("it lists the documents of the organization alone", async () => {
  render(<OrgDocuments core={core} organization="o1" name="Acme" />);

  expect(await screen.findByText("Org plan")).toBeTruthy();
  expect(screen.queryByText("Other plan")).toBeNull();
  expect(screen.queryByText("Own notes")).toBeNull();
  expect(screen.getByText("Ada", { selector: "td" })).toBeTruthy();
  expect(screen.getByTitle("Ada")).toBeTruthy();
});

test("it says so when no bot of the organization made a document", async () => {
  render(<OrgDocuments core={core} organization="o3" name="Beta" />);

  expect(
    await screen.findByText(
      "No bot of this organization has made a document yet.",
    ),
  ).toBeTruthy();
});
