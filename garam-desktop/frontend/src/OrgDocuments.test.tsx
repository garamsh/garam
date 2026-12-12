import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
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

test("a document of two organizations shows in each", async () => {
  const both = {
    ...core,
    documentOrganizations: async () => [
      { item: "d1", organization: "o1" },
      { item: "d1", organization: "o2" },
    ],
  } as HubCore;
  const { unmount } = render(
    <OrgDocuments core={both} organization="o1" name="Acme" />,
  );
  expect(await screen.findByText("Org plan")).toBeTruthy();
  unmount();
  render(<OrgDocuments core={both} organization="o2" name="Beta" />);
  expect(await screen.findByText("Org plan")).toBeTruthy();
});

test("the folders hold the count of the organization's documents and choose them", async () => {
  const folder = (id: string, name: string) => ({
    id,
    name,
    parent: "",
    creator: "owner",
    createdAt: "2026-12-11T10:00:00Z",
    rules: [],
  });
  const withFolders = {
    ...core,
    documents: async () => [
      doc("d1", "Org plan", "f1"),
      doc("d2", "Org notes", "f1"),
      doc("d3", "Org brief"),
      doc("d4", "Other plan", "f2"),
    ],
    documentOrganizations: async () => [
      { item: "d1", organization: "o1" },
      { item: "d2", organization: "o1" },
      { item: "d3", organization: "o1" },
      { item: "d4", organization: "o2" },
    ],
    documentFolders: async () => ({
      folders: [folder("f1", "Specs"), folder("f2", "Private")],
      top: [],
    }),
  } as HubCore;
  render(<OrgDocuments core={withFolders} organization="o1" name="Acme" />);

  const list = await screen.findByRole("list", { name: "Folders" });
  const all = within(list).getByRole("button", { name: /^All/ });
  expect(all.textContent).toContain("3");
  expect(
    within(list).getByRole("button", { name: /Specs/ }).textContent,
  ).toContain("2");
  expect(within(list).queryByRole("button", { name: /Private/ })).toBeNull();

  fireEvent.click(within(list).getByRole("button", { name: /Specs/ }));

  expect(await screen.findByText("Org plan")).toBeTruthy();
  expect(screen.getByText("Org notes")).toBeTruthy();
  expect(screen.queryByText("Org brief")).toBeNull();
  expect(
    within(list)
      .getByRole("button", { name: /Specs/ })
      .getAttribute("aria-current"),
  ).toBeTruthy();
});
